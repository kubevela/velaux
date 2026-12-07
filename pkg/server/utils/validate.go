/*
Copyright 2021 The KubeVela Authors.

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

package utils

import (
	"regexp"
	"unicode"

	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
)

var (
	nameRegexp  = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)
	emailRegexp = regexp.MustCompile(`^[a-z0-9._%+\-]+@[a-z0-9.\-]+\.[a-z]{2,4}$`)
)

// IsValidName is whether s can name a user, project or other record.
func IsValidName(s string) bool {
	return len(s) <= datastore.PrimaryKeyMaxLength && len(s) >= 2 && nameRegexp.MatchString(s)
}

// IsValidEmail is whether s is an email address VelaUX takes.
func IsValidEmail(s string) bool {
	return emailRegexp.MatchString(s)
}

// IsValidPassword is whether s is a password VelaUX takes: 8 to 16
// characters, with a letter and a number.
func IsValidPassword(s string) bool {
	if len(s) < 8 || len(s) > 16 {
		return false
	}
	letter, num := false, false
	for _, c := range s {
		switch {
		case unicode.IsNumber(c):
			num = true
		case unicode.IsLetter(c):
			letter = true
		}
	}
	return letter && num
}
