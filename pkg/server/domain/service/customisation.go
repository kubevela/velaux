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
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/oam-dev/kubevela/apis/types"

	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// CustomisationConfigMapName is the ConfigMap in vela-system holding how this
// VelaUX is branded, its logo and the words it uses for its concepts, unless
// the server is given another.
const CustomisationConfigMapName = "velaux-configuration"

const (
	customisationLogoKey        = "logoURL"
	customisationIconKey        = "iconURL"
	customisationTitleKey       = "pageTitle"
	customisationSidebarKey     = "sidebarColor"
	customisationAccentKey      = "accentColor"
	customisationTerminologyKey = "terminology"
	customisationComingSoonKey  = "showComingSoon"
)

// customisationKeys are the ConfigMap keys the customisation owns; an update
// replaces these and leaves any other key alone.
var customisationKeys = []string{
	customisationLogoKey, customisationIconKey, customisationTitleKey, customisationSidebarKey,
	customisationAccentKey, customisationTerminologyKey, customisationComingSoonKey,
}

// termName is a word the UI may rename: one capitalised word, as it is written
// in the UI's own text.
var termName = regexp.MustCompile(`^[A-Z][a-zA-Z]*$`)

// maxPageTitle bounds the browser tab's title.
const maxPageTitle = 100

// hexColor is a colour as the sidebar takes it: #rgb or #rrggbb.
var hexColor = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)

// CustomisationService reads and writes the branding of this VelaUX.
type CustomisationService interface {
	Get(ctx context.Context) (*apisv1.Customisation, error)
	Update(ctx context.Context, c apisv1.Customisation) (*apisv1.Customisation, error)
}

type customisationServiceImpl struct {
	KubeClient client.Client `inject:"kubeClient"`
	// ConfigMapName is the ConfigMap in vela-system this server's branding is
	// kept in; empty is CustomisationConfigMapName.
	ConfigMapName string
}

// NewCustomisationService is the branding kept in the ConfigMap named.
func NewCustomisationService(configMapName string) CustomisationService {
	return &customisationServiceImpl{ConfigMapName: configMapName}
}

func (s *customisationServiceImpl) name() string {
	if s.ConfigMapName == "" {
		return CustomisationConfigMapName
	}
	return s.ConfigMapName
}

// Get reads the customisation; without the ConfigMap, nothing is customised.
func (s *customisationServiceImpl) Get(ctx context.Context) (*apisv1.Customisation, error) {
	cm := &corev1.ConfigMap{}
	if err := s.KubeClient.Get(ctx, client.ObjectKey{Namespace: types.DefaultKubeVelaNS, Name: s.name()}, cm); err != nil {
		if apierrors.IsNotFound(err) {
			return &apisv1.Customisation{ConfigMap: s.name()}, nil
		}
		return nil, err
	}
	c := &apisv1.Customisation{
		ConfigMap:       s.name(),
		ResourceVersion: cm.ResourceVersion,
		// Only the exact "true" the card writes shows what is coming.
		ShowComingSoon: cm.Data[customisationComingSoonKey] == "true",
	}
	// A ConfigMap edited with kubectl is not validated: a value the card would
	// refuse is ignored, and said so.
	for _, f := range []struct {
		key   string
		field *string
		valid func(string) bool
		want  string
	}{
		{customisationLogoKey, &c.LogoURL, validImageURL, "an http(s), data:image or same-origin URL"},
		{customisationIconKey, &c.IconURL, validImageURL, "an http(s), data:image or same-origin URL"},
		{customisationTitleKey, &c.PageTitle, validPageTitle, fmt.Sprintf("one line of at most %d characters", maxPageTitle)},
		{customisationSidebarKey, &c.SidebarColor, hexColor.MatchString, "a hex colour, #rgb or #rrggbb"},
		{customisationAccentKey, &c.AccentColor, hexColor.MatchString, "a hex colour, #rgb or #rrggbb"},
	} {
		value := cm.Data[f.key]
		if value != "" && !f.valid(value) {
			klog.Warningf("customisation %s ignored: %q", f.key, value)
			c.Warnings = append(c.Warnings, fmt.Sprintf("the %s in the %s ConfigMap is ignored: it is not %s", f.key, s.name(), f.want))
			continue
		}
		*f.field = value
	}
	if raw := cm.Data[customisationTerminologyKey]; raw != "" {
		// Terminology that cannot be read, as JSON or as terms, is ignored whole.
		if err := json.Unmarshal([]byte(raw), &c.Terminology); err != nil {
			klog.Warningf("customisation terminology ignored: %v", err)
			c.Terminology = nil
			c.TerminologyError = fmt.Sprintf("the terminology in the %s ConfigMap could not be read: %v", s.name(), err)
		}
		// A term the card would refuse is ignored alone, and said so.
		names := make([]string, 0, len(c.Terminology))
		for name := range c.Terminology {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			if !validTerm(name, c.Terminology[name]) {
				klog.Warningf("customisation term %q ignored", name)
				c.Warnings = append(c.Warnings, fmt.Sprintf("the term %q in the %s ConfigMap's terminology is ignored: "+
					"it must be one capitalised word with a singular and a plural", name, s.name()))
				delete(c.Terminology, name)
			}
		}
	}
	return c, nil
}

// validTerm is whether a term may rename a word: the word is one capitalised
// word as the UI writes it, and the term has a singular and a plural.
func validTerm(name string, term apisv1.Term) bool {
	return termName.MatchString(name) && strings.TrimSpace(term.Singular) != "" && strings.TrimSpace(term.Plural) != ""
}

// Update replaces the customisation, leaving the ConfigMap's other keys alone.
func (s *customisationServiceImpl) Update(ctx context.Context, c apisv1.Customisation) (*apisv1.Customisation, error) {
	c.TerminologyError, c.Warnings = "", nil
	if err := validateCustomisation(c); err != nil {
		return nil, err
	}
	data := map[string]string{}
	for key, value := range map[string]string{
		customisationTitleKey:   c.PageTitle,
		customisationLogoKey:    c.LogoURL,
		customisationIconKey:    c.IconURL,
		customisationSidebarKey: c.SidebarColor,
		customisationAccentKey:  c.AccentColor,
	} {
		if value != "" {
			data[key] = value
		}
	}
	if c.ShowComingSoon {
		data[customisationComingSoonKey] = "true"
	}
	if len(c.Terminology) > 0 {
		raw, err := json.Marshal(c.Terminology)
		if err != nil {
			return nil, err
		}
		data[customisationTerminologyKey] = string(raw)
	}
	cm := &corev1.ConfigMap{}
	err := s.KubeClient.Get(ctx, client.ObjectKey{Namespace: types.DefaultKubeVelaNS, Name: s.name()}, cm)
	switch {
	case c.ResourceVersion != "" && (apierrors.IsNotFound(err) || err == nil && cm.ResourceVersion != c.ResourceVersion):
		return nil, bcode.ErrCustomisationChanged
	case apierrors.IsNotFound(err):
		cm = &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Name: s.name(), Namespace: types.DefaultKubeVelaNS},
			Data:       data,
		}
		err = s.KubeClient.Create(ctx, cm)
	case err == nil:
		if cm.Data == nil {
			cm.Data = map[string]string{}
		}
		for _, key := range customisationKeys {
			delete(cm.Data, key)
		}
		for key, value := range data {
			cm.Data[key] = value
		}
		err = s.KubeClient.Update(ctx, cm)
	}
	if apierrors.IsConflict(err) {
		return nil, bcode.ErrCustomisationChanged
	}
	if err != nil {
		return nil, err
	}
	c.ResourceVersion = cm.ResourceVersion
	c.ConfigMap = s.name()
	return &c, nil
}

// validImageURL is whether an image URL is one the page may load: http(s),
// a data image, or a path on this origin.
func validImageURL(url string) bool {
	return strings.HasPrefix(url, "https://") || strings.HasPrefix(url, "http://") ||
		strings.HasPrefix(url, "data:image/") || strings.HasPrefix(url, "/")
}

// validPageTitle is whether a title fits the browser tab: one line, bounded.
func validPageTitle(title string) bool {
	return len(title) <= maxPageTitle && !strings.ContainsAny(title, "\r\n\t")
}

func validateCustomisation(c apisv1.Customisation) error {
	for _, url := range []string{c.LogoURL, c.IconURL} {
		if url != "" && !validImageURL(url) {
			return bcode.ErrInvalidCustomisation
		}
	}
	if !validPageTitle(c.PageTitle) {
		return bcode.ErrInvalidCustomisation
	}
	for _, color := range []string{c.SidebarColor, c.AccentColor} {
		if color != "" && !hexColor.MatchString(color) {
			return bcode.ErrInvalidCustomisation
		}
	}
	for name, term := range c.Terminology {
		if !validTerm(name, term) {
			return bcode.ErrInvalidCustomisation
		}
	}
	return nil
}
