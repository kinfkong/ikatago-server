package event

import (
	"sync"
)

// Service type
type Service struct {
	bus Bus
}

var serviceInstance *Service
var serviceMu sync.Mutex

// GetService returns the singleton instance of the Service
func GetService() *Service {
	serviceMu.Lock()
	defer serviceMu.Unlock()
	if serviceInstance == nil {
		bus := New()
		serviceInstance = &Service{
			bus: bus,
		}
	}

	return serviceInstance
}

// Publish publishes the event
func (service *Service) Publish(topic string, args ...interface{}) {
	service.bus.Publish(topic, args...)
}

// Publish publishes the event
func (service *Service) SubscribeAsync(topic string, fn interface{}, transactional bool) {
	service.bus.SubscribeAsync(topic, fn, transactional)
}

// Subscribe subscribes the event
func (service *Service) Subscribe(topic string, fn interface{}) error {
	return service.bus.Subscribe(topic, fn)
}

func (service *Service) Unsubscribe(topic string, handler interface{}) error {
	return service.bus.Unsubscribe(topic, handler)
}
func (service *Service) WaitAsync() {
	service.bus.WaitAsync()
}
