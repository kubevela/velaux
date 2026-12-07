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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/oam-dev/kubevela/apis/types"
	common2 "github.com/oam-dev/kubevela/pkg/utils/common"

	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

func TestCustomisationRoundTrip(t *testing.T) {
	ctx := context.Background()
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).Build()
	svc := &customisationServiceImpl{KubeClient: cli}

	empty, err := svc.Get(ctx)
	require.NoError(t, err)
	assert.Equal(t, &apisv1.Customisation{ConfigMap: CustomisationConfigMapName}, empty, "no ConfigMap means the defaults")

	want := apisv1.Customisation{
		PageTitle:      "Guidewire Platform",
		LogoURL:        "https://example.com/logo.svg",
		SidebarColor:   "#e6f1f6",
		AccentColor:    "#00739d",
		ShowComingSoon: true,
		Terminology: map[string]apisv1.Term{
			"Environment": {Singular: "Stage", Plural: "Stages"},
			"Cluster":     {Singular: "Region", Plural: "Regions"},
		},
	}
	saved, err := svc.Update(ctx, want)
	require.NoError(t, err)
	want.ResourceVersion, want.ConfigMap = saved.ResourceVersion, CustomisationConfigMapName
	got, err := svc.Get(ctx)
	require.NoError(t, err)
	assert.Equal(t, &want, got)

	cm := &corev1.ConfigMap{}
	require.NoError(t, cli.Get(ctx, client.ObjectKey{Namespace: types.DefaultKubeVelaNS, Name: CustomisationConfigMapName}, cm))
	assert.Equal(t, "https://example.com/logo.svg", cm.Data["logoURL"])
	assert.Equal(t, "#e6f1f6", cm.Data["sidebarColor"])
	assert.Equal(t, "Guidewire Platform", cm.Data["pageTitle"])
	assert.Equal(t, "true", cm.Data["showComingSoon"])
	assert.JSONEq(t, `{"Environment":{"singular":"Stage","plural":"Stages"},"Cluster":{"singular":"Region","plural":"Regions"}}`, cm.Data["terminology"])

	// A second update replaces the first, including dropping a term.
	_, err = svc.Update(ctx, apisv1.Customisation{Terminology: map[string]apisv1.Term{"Cluster": {Singular: "Region", Plural: "Regions"}}})
	require.NoError(t, err)
	got, err = svc.Get(ctx)
	require.NoError(t, err)
	assert.Empty(t, got.LogoURL)
	assert.False(t, got.ShowComingSoon, "an update without it hides what is coming again")
	assert.Len(t, got.Terminology, 1)
}

func TestCustomisationRefusesWhatItCannotUse(t *testing.T) {
	svc := &customisationServiceImpl{KubeClient: fake.NewClientBuilder().WithScheme(common2.Scheme).Build()}
	for name, c := range map[string]apisv1.Customisation{
		"a logo that is no URL":   {LogoURL: "javascript:alert(1)"},
		"a colour that is no hex": {SidebarColor: "red; background: url(x)"},
		"a title over two lines":  {PageTitle: "one\ntwo"},
		"a term that is no word":  {Terminology: map[string]apisv1.Term{"cluster stuff": {Singular: "A", Plural: "B"}}},
		"a term with no singular": {Terminology: map[string]apisv1.Term{"Cluster": {Plural: "Regions"}}},
	} {
		_, err := svc.Update(context.Background(), c)
		assert.ErrorIs(t, err, bcode.ErrInvalidCustomisation, name)
	}
}

func TestCustomisationShowsComingSoonOnlyWhenTrue(t *testing.T) {
	for value, want := range map[string]bool{"true": true, "": false, "false": false, "yes": false, "TRUE": false} {
		cm := &corev1.ConfigMap{}
		cm.Name, cm.Namespace = CustomisationConfigMapName, types.DefaultKubeVelaNS
		cm.Data = map[string]string{"showComingSoon": value}
		svc := &customisationServiceImpl{KubeClient: fake.NewClientBuilder().WithScheme(common2.Scheme).WithObjects(cm).Build()}
		got, err := svc.Get(context.Background())
		require.NoError(t, err)
		assert.Equal(t, want, got.ShowComingSoon, "showComingSoon: %q", value)
	}
}

func TestCustomisationUpdateKeepsKeysItDoesNotOwn(t *testing.T) {
	ctx := context.Background()
	cm := &corev1.ConfigMap{}
	cm.Name, cm.Namespace = CustomisationConfigMapName, types.DefaultKubeVelaNS
	cm.Data = map[string]string{"previewFeatures": "modules", "logoURL": "https://example.com/old.svg", "pageTitle": "Old"}
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).WithObjects(cm).Build()
	svc := &customisationServiceImpl{KubeClient: cli}

	_, err := svc.Update(ctx, apisv1.Customisation{PageTitle: "New"})
	require.NoError(t, err)

	got := &corev1.ConfigMap{}
	require.NoError(t, cli.Get(ctx, client.ObjectKey{Namespace: types.DefaultKubeVelaNS, Name: CustomisationConfigMapName}, got))
	assert.Equal(t, map[string]string{"previewFeatures": "modules", "pageTitle": "New"}, got.Data,
		"the card's own keys are replaced, any other key is left alone")
}

func TestCustomisationIgnoresStoredValuesItCannotUse(t *testing.T) {
	cm := &corev1.ConfigMap{}
	cm.Name, cm.Namespace = CustomisationConfigMapName, types.DefaultKubeVelaNS
	cm.Data = map[string]string{
		"logoURL":      "javascript:alert(1)",
		"iconURL":      "/icon.svg",
		"sidebarColor": "red",
		"accentColor":  "#00739d",
		"pageTitle":    "one\ntwo",
	}
	svc := &customisationServiceImpl{KubeClient: fake.NewClientBuilder().WithScheme(common2.Scheme).WithObjects(cm).Build()}
	got, err := svc.Get(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "/icon.svg", got.IconURL)
	assert.Equal(t, "#00739d", got.AccentColor)
	assert.Empty(t, got.LogoURL)
	assert.Empty(t, got.SidebarColor)
	assert.Empty(t, got.PageTitle)
	require.Len(t, got.Warnings, 3)
	assert.Contains(t, got.Warnings[0], "logoURL")
	assert.Contains(t, got.Warnings[1], "pageTitle")
	assert.Contains(t, got.Warnings[2], "sidebarColor")
}

func TestCustomisationRefusesAStaleSave(t *testing.T) {
	ctx := context.Background()
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).Build()
	svc := &customisationServiceImpl{KubeClient: cli}

	read, err := svc.Get(ctx)
	require.NoError(t, err)
	assert.Empty(t, read.ResourceVersion, "no ConfigMap has no version")

	first, err := svc.Update(ctx, apisv1.Customisation{PageTitle: "First"})
	require.NoError(t, err)
	require.NotEmpty(t, first.ResourceVersion, "a save returns the version it wrote")

	// Two cards opened on the first save; one saves, then the other.
	_, err = svc.Update(ctx, apisv1.Customisation{PageTitle: "Second", ResourceVersion: first.ResourceVersion})
	require.NoError(t, err)
	_, err = svc.Update(ctx, apisv1.Customisation{PageTitle: "Third", ResourceVersion: first.ResourceVersion})
	assert.ErrorIs(t, err, bcode.ErrCustomisationChanged)

	got, err := svc.Get(ctx)
	require.NoError(t, err)
	assert.Equal(t, "Second", got.PageTitle)

	// A request with no version, as a script sends, saves regardless.
	_, err = svc.Update(ctx, apisv1.Customisation{PageTitle: "Scripted"})
	require.NoError(t, err)
}

func TestCustomisationDropsStoredTermsItCannotUse(t *testing.T) {
	cm := &corev1.ConfigMap{}
	cm.Name, cm.Namespace = CustomisationConfigMapName, types.DefaultKubeVelaNS
	cm.Data = map[string]string{
		"terminology": `{"Application":{"singular":"Service","plural":"Services"},` +
			`"Cluster":{"singular":"","plural":"Regions"},` +
			`"Environment":{"singular":"Stage","plural":" "},` +
			`"target":{"singular":"Namespace","plural":"Namespaces"}}`,
	}
	svc := &customisationServiceImpl{KubeClient: fake.NewClientBuilder().WithScheme(common2.Scheme).WithObjects(cm).Build()}
	got, err := svc.Get(context.Background())
	require.NoError(t, err)
	assert.Equal(t, map[string]apisv1.Term{"Application": {Singular: "Service", Plural: "Services"}}, got.Terminology)
	assert.Empty(t, got.TerminologyError)
	require.Len(t, got.Warnings, 3)
	assert.Contains(t, got.Warnings[0], `"Cluster"`)
	assert.Contains(t, got.Warnings[1], `"Environment"`)
	assert.Contains(t, got.Warnings[2], `"target"`)
	_, err = svc.Update(context.Background(), *got)
	assert.NoError(t, err, "what is read can be saved back")
}
