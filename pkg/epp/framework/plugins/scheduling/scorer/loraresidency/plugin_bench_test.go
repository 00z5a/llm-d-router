/*
Copyright 2026 The llm-d Authors.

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

package loraresidency

import (
	"fmt"
	"testing"
	"time"

	k8stypes "k8s.io/apimachinery/pkg/types"

	fwkdl "github.com/llm-d/llm-d-router/pkg/epp/framework/interface/datalayer"
	fwksched "github.com/llm-d/llm-d-router/pkg/epp/framework/interface/scheduling"
)

// BenchmarkScore scores an adapter request on pods that each serve 4 adapters
// from GPU and hold the rest of their adapters in the CPU cache.
func BenchmarkScore(b *testing.B) {
	for _, pods := range []int{50, 200} {
		for _, adapters := range []int{8, 32} {
			b.Run(fmt.Sprintf("pods_%d_adapters_%d", pods, adapters), func(b *testing.B) {
				benchmarkScore(b, pods, adapters)
			})
		}
	}
}

func benchmarkScore(b *testing.B, pods, adapters int) {
	params := DefaultParameters()
	params.BaseModels = []string{"base"}
	params.MaxCPULoras = adapters
	p, err := newPlugin("bench", params)
	if err != nil {
		b.Fatal(err)
	}
	now := time.Unix(1_000_000, 0)
	p.now = func() time.Time { return now }
	list := make([]fwksched.Endpoint, pods)
	for i := range list {
		obj := fwkdl.NewEndpoint(&fwkdl.EndpointMetadata{
			ID: k8stypes.NamespacedName{Namespace: "ns", Name: fmt.Sprintf("pod-%d", i)},
		}, nil)
		if err := p.Extract(ctx, fwkdl.EndpointEvent{Type: fwkdl.EventAddOrUpdate, Endpoint: obj}); err != nil {
			b.Fatal(err)
		}
		obj.UpdateMetrics(&fwkdl.Metrics{
			ActiveModels: map[string]int{}, WaitingModels: map[string]int{},
			MaxActiveModels: 4, UpdateTime: now,
		})
		list[i] = fwksched.NewEndpoint(obj.GetMetadata(), obj.GetMetrics(), obj.GetAttributes())
		p.mu.Lock()
		pod := p.pod(endpointID(list[i]))
		pod.SetCapacity(4, adapters)
		for a := range adapters {
			t := now.Add(time.Duration(a) * time.Second)
			name := fmt.Sprintf("lora-%d", (a+i)%adapters)
			pod.Started(name, t)
			pod.Finished(name, t, true)
		}
		p.mu.Unlock()
	}
	req := &fwksched.InferenceRequest{TargetModel: "lora-0"}
	if got := len(p.Score(ctx, req, list)); got != pods {
		b.Fatalf("scored %d endpoints, want %d", got, pods)
	}
	b.ReportAllocs()
	for b.Loop() {
		p.Score(ctx, req, list)
	}
}
