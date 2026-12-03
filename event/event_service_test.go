package event

import (
	"math/rand"
	"reflect"
	"sync"
	"testing"
)

func addEventCount(events map[string]int, event string, mu *sync.Mutex) {
	mu.Lock()
	defer mu.Unlock()
	num, ok := events[event]
	if !ok {
		num = 0
	}
	num += 1
	events[event] = num
}

func TestPublish(t *testing.T) {
	mu := sync.Mutex{}
	rmu := sync.Mutex{}
	eventNames := []string{"event1", "event2", "event3"}
	eventSends := map[string]int{}
	eventReceived := map[string]int{}
	// subscribe the events
	event1Handler := func(value string) {
		if value != "event1_value" {
			t.Fatalf("invalid event value: %v", value)
		}
		addEventCount(eventReceived, "event1", &rmu)
	}
	GetService().Subscribe("event1", event1Handler)

	event2Handler := func(value string) {
		if value != "event2_value" {
			t.Fatalf("invalid event value: %v", value)
		}
		addEventCount(eventReceived, "event2", &rmu)
	}
	GetService().Subscribe("event2", event2Handler)
	event3Handler := func(value string) {
		if value != "event3_value" {
			t.Fatalf("invalid event value: %v", value)
		}
		addEventCount(eventReceived, "event3", &rmu)
	}
	GetService().Subscribe("event3", event3Handler)

	// use 3 go-routines to randomly send the events
	wg := sync.WaitGroup{}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			evt := eventNames[rand.Intn(len(eventNames))]
			addEventCount(eventSends, evt, &mu)
			GetService().Publish(evt, evt+"_value")
		}
	}()
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			evt := eventNames[rand.Intn(len(eventNames))]
			addEventCount(eventSends, evt, &mu)
			GetService().Publish(evt, evt+"_value")
		}
	}()
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			evt := eventNames[rand.Intn(len(eventNames))]
			addEventCount(eventSends, evt, &mu)
			GetService().Publish(evt, evt+"_value")
		}
	}()
	// wait for and sending done
	wg.Wait()
	// unsubscribe all
	GetService().Unsubscribe("event1", event1Handler)
	GetService().Unsubscribe("event2", event2Handler)
	GetService().Unsubscribe("event3", event3Handler)

	// check if event sends equals event received
	isEqual := reflect.DeepEqual(eventSends, eventReceived)
	if !isEqual {
		t.Fatalf("event sends do not equal to event received")
	}

}

func TestPublishEmbeded(t *testing.T) {
	mu := sync.Mutex{}
	rmu := sync.Mutex{}
	eventNames := []string{"event1", "event2", "event3"}
	eventSends := map[string]int{}
	eventReceived := map[string]int{}
	// subscribe the events
	event1Handler := func(value string) {
		if value != "event1_value" {
			t.Fatalf("invalid event value: %v", value)
		}
		addEventCount(eventReceived, "event1", &rmu)
		// publish the event 3 at the same time
		addEventCount(eventSends, "event3", &mu)
		GetService().Publish("event3", "event3_embeded_value")
	}
	GetService().Subscribe("event1", event1Handler)

	event2Handler := func(value string) {
		if value != "event2_value" {
			t.Fatalf("invalid event value: %v", value)
		}
		addEventCount(eventReceived, "event2", &rmu)
		// publish the event 3 in async way 1
		addEventCount(eventSends, "event3", &mu)
		GetService().Publish("event3", "event3_embeded_value")
	}
	GetService().SubscribeAsync("event2", event2Handler, true)

	event3Handler := func(value string) {
		if value != "event3_value" && value != "event3_embeded_value" {
			t.Fatalf("invalid event value: %v", value)
		}
		addEventCount(eventReceived, "event3", &rmu)
	}
	GetService().Subscribe("event3", event3Handler)
	// use 3 go-routines to randomly send the events
	wg := sync.WaitGroup{}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 500; i++ {
			evt := eventNames[rand.Intn(len(eventNames))]
			addEventCount(eventSends, evt, &mu)
			GetService().Publish(evt, evt+"_value")
		}
	}()
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 500; i++ {
			evt := eventNames[rand.Intn(len(eventNames))]
			addEventCount(eventSends, evt, &mu)
			GetService().Publish(evt, evt+"_value")
		}
	}()
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 500; i++ {
			evt := eventNames[rand.Intn(len(eventNames))]
			addEventCount(eventSends, evt, &mu)
			GetService().Publish(evt, evt+"_value")
		}
	}()
	// wait for and sending done
	wg.Wait()
	GetService().WaitAsync()

	GetService().Unsubscribe("event1", event1Handler)
	GetService().Unsubscribe("event2", event2Handler)
	GetService().Unsubscribe("event3", event3Handler)

	// check if event sends equals event received
	isEqual := reflect.DeepEqual(eventSends, eventReceived)
	if !isEqual {
		t.Fatalf("event sends do not equal to event received")
	}
}
