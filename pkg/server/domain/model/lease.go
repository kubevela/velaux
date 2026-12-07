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

package model

import "time"

func init() {
	RegisterModel(&Lease{})
}

// Lease is a turn at some work that replicas sharing a store take one at a
// time, or a claim one of them wins for good. It is made with Add, which
// every store lets one caller do at once.
type Lease struct {
	BaseModel
	Name string `json:"name" gorm:"primaryKey"`
	// Token is the holder's, so only it releases the lease.
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// TableName return custom table name
func (l *Lease) TableName() string {
	return tableNamePrefix + "lease"
}

// ShortTableName return custom table name
func (l *Lease) ShortTableName() string {
	return "lease"
}

// PrimaryKey return custom primary key
func (l *Lease) PrimaryKey() string {
	return l.Name
}

// Index return custom index
func (l *Lease) Index() map[string]interface{} {
	return map[string]interface{}{"name": l.Name}
}
