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

package utils

import (
	"context"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apiserver/pkg/endpoints/request"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// NewServerClient returns a client that acts as VelaUX itself, whatever user the request carries:
// for VelaUX's own records and the system reads it makes on a user's behalf.
func NewServerClient(cli client.Client) client.Client {
	return &serverClient{Client: cli}
}

// asServer drops the user to impersonate.
func asServer(ctx context.Context) context.Context {
	return request.WithUser(ctx, nil)
}

type serverClient struct {
	client.Client
}

// Get .
func (c *serverClient) Get(ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
	return c.Client.Get(asServer(ctx), key, obj, opts...)
}

// List .
func (c *serverClient) List(ctx context.Context, list client.ObjectList, opts ...client.ListOption) error {
	return c.Client.List(asServer(ctx), list, opts...)
}

// Create .
func (c *serverClient) Create(ctx context.Context, obj client.Object, opts ...client.CreateOption) error {
	return c.Client.Create(asServer(ctx), obj, opts...)
}

// Delete .
func (c *serverClient) Delete(ctx context.Context, obj client.Object, opts ...client.DeleteOption) error {
	return c.Client.Delete(asServer(ctx), obj, opts...)
}

// Update .
func (c *serverClient) Update(ctx context.Context, obj client.Object, opts ...client.UpdateOption) error {
	return c.Client.Update(asServer(ctx), obj, opts...)
}

// Patch .
func (c *serverClient) Patch(ctx context.Context, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
	return c.Client.Patch(asServer(ctx), obj, patch, opts...)
}

// Apply .
func (c *serverClient) Apply(ctx context.Context, obj runtime.ApplyConfiguration, opts ...client.ApplyOption) error {
	return c.Client.Apply(asServer(ctx), obj, opts...)
}

// DeleteAllOf .
func (c *serverClient) DeleteAllOf(ctx context.Context, obj client.Object, opts ...client.DeleteAllOfOption) error {
	return c.Client.DeleteAllOf(asServer(ctx), obj, opts...)
}

// Status .
func (c *serverClient) Status() client.SubResourceWriter {
	return &serverSubResourceClient{SubResourceClient: c.Client.SubResource("status")}
}

// SubResource .
func (c *serverClient) SubResource(subResource string) client.SubResourceClient {
	return &serverSubResourceClient{SubResourceClient: c.Client.SubResource(subResource)}
}

type serverSubResourceClient struct {
	client.SubResourceClient
}

// Get .
func (c *serverSubResourceClient) Get(ctx context.Context, obj, subResource client.Object, opts ...client.SubResourceGetOption) error {
	return c.SubResourceClient.Get(asServer(ctx), obj, subResource, opts...)
}

// Create .
func (c *serverSubResourceClient) Create(ctx context.Context, obj, subResource client.Object, opts ...client.SubResourceCreateOption) error {
	return c.SubResourceClient.Create(asServer(ctx), obj, subResource, opts...)
}

// Update .
func (c *serverSubResourceClient) Update(ctx context.Context, obj client.Object, opts ...client.SubResourceUpdateOption) error {
	return c.SubResourceClient.Update(asServer(ctx), obj, opts...)
}

// Patch .
func (c *serverSubResourceClient) Patch(ctx context.Context, obj client.Object, patch client.Patch, opts ...client.SubResourcePatchOption) error {
	return c.SubResourceClient.Patch(asServer(ctx), obj, patch, opts...)
}

// Apply .
func (c *serverSubResourceClient) Apply(ctx context.Context, obj runtime.ApplyConfiguration, opts ...client.SubResourceApplyOption) error {
	return c.SubResourceClient.Apply(asServer(ctx), obj, opts...)
}
