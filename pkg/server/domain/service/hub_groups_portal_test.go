/*
Copyright 2026 The KubeVela Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// groupedIdentity proves each user with their name, and knows their groups:
// a user missing from groups is a service account, not held to any.
type groupedIdentity struct {
	userAsIdentity
	groups map[string][]string
}

func (g groupedIdentity) GroupsOf(_ context.Context, user string) ([]string, bool, error) {
	groups, held := g.groups[user]
	return groups, held, nil
}

// regionHubs are a portal's hubs eu (eu-access), us (us-access) and old (too
// old to say), as the health check found them.
func regionHubs(t *testing.T) (*hubServiceImpl, map[string]*keyHub) {
	t.Helper()
	ctx := context.Background()
	svc, _ := hubs(t)
	svc.Identity = groupedIdentity{groups: map[string][]string{"fionnuala": {"eu-access"}, "muireann": nil}}
	found := map[string]*keyHub{}
	for name, trust := range map[string]*apisv1.PortalTrust{
		"eu":  {PortalKey: "cG9ydGFsLWtleQ==", RequiredGroups: []string{"eu-access"}},
		"us":  {PortalKey: "cG9ydGFsLWtleQ==", RequiredGroups: []string{"us-access"}},
		"old": nil,
	} {
		found[name] = &keyHub{expires: map[string]time.Time{euKey: time.Now().Add(60 * 24 * time.Hour)}, created: map[string]time.Time{euKey: time.Now()}, trust: trust}
		_, err := svc.CreateHub(ctx, apisv1.CreateHubRequest{Name: name, URL: found[name].serve(t).URL, Key: euKey})
		require.NoError(t, err)
	}
	svc.CheckHubs(ctx)
	return svc, found
}

func TestThePortalLearnsEachHubsRequiredGroups(t *testing.T) {
	svc, _ := regionHubs(t)
	eu, err := svc.GetHub(context.Background(), "eu")
	require.NoError(t, err)
	assert.Equal(t, []string{"eu-access"}, eu.RequiredGroups)
	old, err := svc.GetHub(context.Background(), "old")
	require.NoError(t, err)
	assert.Empty(t, old.RequiredGroups)
}

func TestThePortalMarksTheHubsAUserCannotEnter(t *testing.T) {
	ctx := context.Background()
	svc, _ := regionHubs(t)
	closed := func(user string) []string {
		list, err := svc.ListHubs(ctx)
		require.NoError(t, err)
		require.NoError(t, svc.MarkClosed(ctx, user, list.Hubs))
		out := []string{}
		for _, h := range list.Hubs {
			if h.Closed {
				out = append(out, h.Name)
			}
		}
		return out
	}
	assert.Equal(t, []string{"us"}, closed("fionnuala"), "in eu-access; old's list is not known, so the hub decides")
	assert.Equal(t, []string{"eu", "us"}, closed("muireann"), "a portal password user carries no groups")
	assert.Empty(t, closed("deploys"), "a service account is not held to groups")
}

func TestThePortalDoesNotCallAHubAUserCannotEnter(t *testing.T) {
	ctx := context.Background()
	svc, found := regionHubs(t)
	before := found["us"].calls()

	err := svc.GetAs(ctx, "us", "/api/v1/envs", "fionnuala", &struct{}{})
	var refused *bcode.Bcode
	require.ErrorAs(t, err, &refused)
	assert.Equal(t, bcode.ErrIdentityGroups.BusinessCode, refused.BusinessCode)
	assert.NotContains(t, refused.Message, "us-access", "the refusal never names the groups")
	assert.Contains(t, refused.Message, "takes only members of certain groups")
	assert.Equal(t, before, found["us"].calls(), "the hub is never asked")
}

func TestAllHubsLeavesOutHubsAUserCannotEnter(t *testing.T) {
	ctx := context.Background()
	svc, found := regionHubs(t)
	all := &allHubsServiceImpl{HubService: svc, cache: newHubReadCache()}
	before := found["us"].calls()

	resp, err := all.AllHubsApplications(ctx, "fionnuala", HubRead{})
	require.NoError(t, err)
	names := []string{}
	for _, h := range resp.Hubs {
		names = append(names, h.Name)
	}
	assert.ElementsMatch(t, []string{"eu", "old"}, names)
	assert.Equal(t, before, found["us"].calls(), "us is not read for her")

	_, err = all.AllHubsApplications(ctx, "fionnuala", HubRead{Hub: "us"})
	var refused *bcode.Bcode
	require.ErrorAs(t, err, &refused, "nor when it is the one hub asked for")
	assert.Equal(t, bcode.ErrIdentityGroups.BusinessCode, refused.BusinessCode)
	assert.NotContains(t, refused.Message, "us-access")
}

func TestAGroupsRefusalRereadsTheHub(t *testing.T) {
	ctx := context.Background()
	svc, found := regionHubs(t)
	found["old"].mu.Lock()
	found["old"].trust = &apisv1.PortalTrust{PortalKey: "cG9ydGFsLWtleQ==", RequiredGroups: []string{"ap-access"}}
	found["old"].mu.Unlock()

	svc.HubRefusedGroups("old")
	assert.Eventually(t, func() bool {
		h, err := svc.GetHub(ctx, "old")
		return err == nil && len(h.RequiredGroups) == 1
	}, 5*time.Second, 20*time.Millisecond, "the portal learns the hub's list at once, not at the next check")
}

func TestThePortalReadsAUsersGroupsFromTheirSignIn(t *testing.T) {
	ctx := context.Background()
	idp := newIdP(t)
	svc, _, _ := identities(t, idp)
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "fionnuala", Email: "fionnuala@example.com", DexSub: "CglmaW9ubnVhbGESBGxkYXA"}))
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "muireann", Email: "muireann@example.com"}))
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "deploys", Service: true}))
	signIn := idp.token(t, map[string]interface{}{"email": "fionnuala@example.com", "email_verified": true, "groups": []string{"eu-access", "eu-platform-admins"}})
	require.NoError(t, svc.KeepLogin(ctx, "fionnuala", (&oauth2.Token{AccessToken: "at", RefreshToken: "r"}).WithExtra(map[string]interface{}{"id_token": signIn})))

	for _, c := range []struct {
		user   string
		groups []string
		held   bool
	}{{"fionnuala", []string{"eu-access", "eu-platform-admins"}, true}, {"muireann", nil, true}, {"deploys", nil, false}} {
		groups, held, err := svc.GroupsOf(ctx, c.user)
		require.NoError(t, err)
		assert.Equal(t, c.groups, groups, c.user)
		assert.Equal(t, c.held, held, c.user)
	}
}
