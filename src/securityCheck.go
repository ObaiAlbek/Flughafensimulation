package airport

import (
	"fmt"
	"time"
)

var prohibitedItems = map[string]bool{"Knife": true, "Gun": true, "Explosives": true}

type SecurityCheck struct {
	processingTime time.Duration
	queue          chan securityCheckPassengerData
}

type securityCheckPassengerData struct {
	p   Passenger
	err chan error
}

func NewSecurityCheck(processingTime time.Duration) SecurityCheck {
	return SecurityCheck{
		processingTime: processingTime,
		queue:          make(chan securityCheckPassengerData),
	}
}

func (sc *SecurityCheck) Start() {
	defer fmt.Println("security check terminated")
	for element := range sc.queue {

		time.Sleep(sc.processingTime)

		//1. check boarding pass
		if element.p.BoardingPass == nil {
			element.err <- fmt.Errorf("no boarding pass. Go to checkin first")
			continue
		}

		if element.p.BoardingPass.Name != element.p.Name {
			element.err <- fmt.Errorf("name %s on ticket does not match", element.p.BoardingPass.Name)
			continue
		}

		//2. check carry on items
		detectedProhibitedItems := []string{}
		for _, item := range element.p.CarryOnItems {
			_, prohibited := prohibitedItems[item]
			if prohibited {
				detectedProhibitedItems = append(detectedProhibitedItems, item)
			}
		}
		if len(detectedProhibitedItems) > 0 {
			element.err <- fmt.Errorf("prohibited item detected: %v", detectedProhibitedItems)
			continue
		}

		element.err <- nil
	}
}

func (sc SecurityCheck) Process(p Passenger) error {
	err := make(chan error)
	sc.queue <- securityCheckPassengerData{p: p, err: err}
	return <-err
}
