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

package server

import (
	"context"
	"time"

	"k8s.io/client-go/tools/leaderelection"
	"k8s.io/client-go/tools/leaderelection/resourcelock"
	"k8s.io/klog/v2"
)

// leaseTiming is how long a Lease is held, renewed within, and retried after.
type leaseTiming struct {
	Lease, Renew, Retry time.Duration
}

// portalLeaseTiming matches the hub's own leader election.
var portalLeaseTiming = leaseTiming{Lease: 15 * time.Second, Renew: 10 * time.Second, Retry: 2 * time.Second}

// leadReleaseWatches runs run only while this replica holds lock, so one
// portal replica polls release watches however many there are. Losing the
// lock stops run and stands for it again, until ctx ends.
func leadReleaseWatches(ctx context.Context, lock resourcelock.Interface, timing leaseTiming, run func(context.Context)) {
	for ctx.Err() == nil {
		elector, err := leaderelection.NewLeaderElector(leaderelection.LeaderElectionConfig{
			Lock:            lock,
			LeaseDuration:   timing.Lease,
			RenewDeadline:   timing.Renew,
			RetryPeriod:     timing.Retry,
			ReleaseOnCancel: true,
			Callbacks: leaderelection.LeaderCallbacks{
				OnStartedLeading: func(ctx context.Context) {
					klog.Infof("polling release watches as %s", lock.Identity())
					run(ctx)
				},
				OnStoppedLeading: func() {},
			},
		})
		if err != nil {
			klog.Errorf("release watches are not polled: %s", err.Error())
			return
		}
		elector.Run(ctx)
	}
}
