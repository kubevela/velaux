/*
 Copyright 2022 The KubeVela Authors.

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

package sync

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/fatih/color"
	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic"
	dynamicInformer "k8s.io/client-go/dynamic/dynamicinformer"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/cache"
	"k8s.io/client-go/util/workqueue"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/oam-dev/kubevela/apis/core.oam.dev/v1beta1"

	"github.com/kubevela/velaux/pkg/server/domain/service"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// maxSyncRetries is how many times a failed application sync is retried before it is dropped.
const maxSyncRetries = 5

// waitForAdminInterval is how often an application is retried while the platform has no admin user.
var waitForAdminInterval = 10 * time.Second

// ApplicationSync sync application from cluster to database
type ApplicationSync struct {
	KubeClient         client.Client              `inject:"kubeClient"`
	KubeConfig         *rest.Config               `inject:"kubeConfig"`
	Store              datastore.DataStore        `inject:"datastore"`
	ProjectService     service.ProjectService     `inject:""`
	UserService        service.UserService        `inject:""`
	ApplicationService service.ApplicationService `inject:""`
	WorkflowService    service.WorkflowService    `inject:""`
	TargetService      service.TargetService      `inject:""`
	EnvService         service.EnvService         `inject:""`
	Queue              workqueue.TypedRateLimitingInterface[*v1beta1.Application]
}

// Start prepares watchers and run their controllers, then waits for process termination signals
func (a *ApplicationSync) Start(ctx context.Context, errorChan chan error) {
	dynamicClient, err := dynamic.NewForConfig(a.KubeConfig)
	if err != nil {
		errorChan <- err
	}

	factory := dynamicInformer.NewFilteredDynamicSharedInformerFactory(dynamicClient, 0, v1.NamespaceAll, nil)
	informer := factory.ForResource(v1beta1.SchemeGroupVersion.WithResource("applications")).Informer()
	getApp := func(obj interface{}) *v1beta1.Application {
		if app, ok := obj.(*v1beta1.Application); ok {
			return app
		}
		var app v1beta1.Application
		if object, ok := obj.(*unstructured.Unstructured); ok {
			if err := runtime.DefaultUnstructuredConverter.FromUnstructured(object.Object, &app); err != nil {
				klog.Errorf("decode the application failure %s", err.Error())
				return &app
			}
		}
		return &app
	}
	cu := &CR2UX{
		ds:                 a.Store,
		cli:                a.KubeClient,
		cache:              sync.Map{},
		projectService:     a.ProjectService,
		userService:        a.UserService,
		applicationService: a.ApplicationService,
		workflowService:    a.WorkflowService,
		targetService:      a.TargetService,
		envService:         a.EnvService,
	}
	if err = cu.initCache(ctx); err != nil {
		errorChan <- err
	}

	go func() {
		for {
			item, down := a.Queue.Get()
			if down {
				break
			}
			app := item
			if err := cu.AddOrUpdate(ctx, app); err != nil {
				requeueFailed(a.Queue, app, err)
			}
			a.Queue.Done(app)
		}
	}()

	addOrUpdateHandler := func(obj interface{}) {
		app := getApp(obj)
		if app.DeletionTimestamp == nil {
			a.Queue.Add(app)
			klog.V(4).Infof("watched update/add app event, namespace: %s, name: %s", app.Namespace, app.Name)
		}
	}

	handlers := cache.ResourceEventHandlerFuncs{
		AddFunc: func(obj interface{}) {
			addOrUpdateHandler(obj)
		},
		UpdateFunc: func(oldObj, obj interface{}) { //nolint:revive,unused
			addOrUpdateHandler(obj)
		},
		DeleteFunc: func(obj interface{}) {
			app := getApp(obj)
			klog.V(4).Infof("watched delete app event, namespace: %s, name: %s", app.Namespace, app.Name)
			a.Queue.Forget(app)
			a.Queue.Done(app)
			err = cu.DeleteApp(ctx, app)
			if err != nil {
				klog.Errorf("Application %-30s Deleted Sync to db err %v", color.WhiteString(app.Namespace+"/"+app.Name), err)
			}
			klog.Infof("delete the application (%s/%s) metadata successfully", app.Namespace, app.Name)
		},
	}
	_, err = informer.AddEventHandler(handlers)
	if err != nil {
		klog.ErrorS(err, "failed to add event handler for application sync")
	}
	klog.Info("app syncing started")
	informer.Run(ctx.Done())
}

// requeueFailed retries an application whose sync failed, up to maxSyncRetries times.
// While the platform has no admin user, it retries every waitForAdminInterval without
// counting toward that limit, since a synced project needs the admin as its owner and
// the informer never resyncs.
func requeueFailed(queue workqueue.TypedRateLimitingInterface[*v1beta1.Application], app *v1beta1.Application, err error) {
	if errors.Is(err, bcode.ErrNoAdminUser) {
		klog.V(2).Infof("application %s/%s waits for the admin user before syncing", app.Namespace, app.Name)
		queue.Forget(app)
		queue.AddAfter(app, waitForAdminInterval)
		return
	}
	failTimes := queue.NumRequeues(app)
	klog.Errorf("fail to add or update application %s: %s, requeue times: %d", app.Name, err.Error(), failTimes)
	if failTimes < maxSyncRetries {
		queue.AddRateLimited(app)
		return
	}
	klog.Errorf("fail to add or update application %s: %s, requeue times reach the limit(%d), give up", app.Name, err.Error(), failTimes)
	queue.Forget(app)
}
