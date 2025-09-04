package airport

import (
	"fmt"
	"math/rand"
	"sort"
	"time"
)

var distantFuture = time.Unix(1<<63-1, 0) // Max value for Unix timestamp

type GateNumber int

type aircraftBoardingData struct {
	ac                *Aircraft
	boardingCompleted chan bool
}

type passengerBoardingData struct {
	passenger     *Passenger
	boardingError chan error
}

type baggageLoadingData struct {
	Baggage
	fn  FlightNumber
	err chan error
}

type Gate struct {
	id                      GateNumber
	walkingTimeFromSecurity time.Duration
	taxiTimeToRunway        time.Duration

	sortedFlights []Flight

	aircrafts  chan aircraftBoardingData
	passengers chan passengerBoardingData
	baggage    chan baggageLoadingData
}

var _ BaggageProcessor = &Gate{}

func NewGate(id GateNumber, walkingTimeFromSecurity time.Duration, taxiTimeToRunway time.Duration) Gate {

	return Gate{id,
		walkingTimeFromSecurity,
		taxiTimeToRunway,
		[]Flight{},
		make(chan aircraftBoardingData, 100),
		make(chan passengerBoardingData),
		make(chan baggageLoadingData),
	}
}

func NewGates(count int) map[GateNumber]*Gate {
	gates := make(map[GateNumber]*Gate)
	for i := range count {
		walkingTime := time.Duration(5+rand.Intn(6)) * time.Second
		taxiTime := time.Duration(5+rand.Intn(6)) * time.Second

		gate := NewGate(GateNumber(i+1), walkingTime, taxiTime)
		gates[GateNumber(i+1)] = &gate
	}
	return gates
}

func (g *Gate) SetFlights(flights []Flight) {
	g.sortedFlights = make([]Flight, len(flights))
	copy(g.sortedFlights, flights)
	sort.Slice(g.sortedFlights, func(i, j int) bool {
		return g.sortedFlights[i].BoardingTime.Before(g.sortedFlights[j].BoardingTime)
	})
}

// Blocks for the walking distance to the gate + the time until the passenger has boarded
func (g *Gate) Process(passenger Passenger) error {
	time.Sleep(g.walkingTimeFromSecurity)
	err := make(chan error)
	g.passengers <- passengerBoardingData{&passenger, err}
	return <-err
}

// Blocks until departure (includes taxi time to runway)
func (g *Gate) ProcessAircraft(ac *Aircraft) {
	done := make(chan bool)
	g.aircrafts <- aircraftBoardingData{ac, done}
	<-done
	time.Sleep(g.taxiTimeToRunway)
}

func (g *Gate) ProcessBaggage(fn FlightNumber, b Baggage) error {
	err := make(chan error)
	g.baggage <- baggageLoadingData{b, fn, err}
	return <-err
}

type FlightStatus int

const (
	WAITING FlightStatus = iota
	BOARDING
	COMPLETED
)

func (g Gate) Start() {
	defer fmt.Println("gate terminated")

	type FlightData struct {
		aircraftBoardingData
		waitingPassengers []passengerBoardingData
		waitingBaggage    []baggageLoadingData
		status            FlightStatus
	}

	data := make(map[FlightNumber]FlightData)

	currentFlight := 0
	for {
		var deadline time.Time = distantFuture
		var flight *Flight = nil

		if currentFlight < len(g.sortedFlights) {
			flight = &g.sortedFlights[currentFlight]
			switch data[flight.Id].status {
			case WAITING:
				deadline = flight.BoardingTime
			case BOARDING:
				deadline = flight.DepartureTime
			}
		}

		select {
		case boardingData := <-g.aircrafts:
			flightNumber := boardingData.ac.Flight.Id
			fd := data[flightNumber]
			fd.aircraftBoardingData = boardingData
			data[flightNumber] = fd

		case passengerData := <-g.passengers:
			flightData := data[passengerData.passenger.BoardingPass.FlightNumber]
			switch flightData.status {
			case WAITING:
				flightData.waitingPassengers = append(flightData.waitingPassengers, passengerData)
			case BOARDING:
				passengerData.boardingError <- flightData.ac.Process(*passengerData.passenger)
			case COMPLETED:
				passengerData.boardingError <- fmt.Errorf("boarding not possible: flight %v already left", flightData.ac.Flight.Id)
			}
			data[passengerData.passenger.BoardingPass.FlightNumber] = flightData

		case baggageData := <-g.baggage:
			flightData := data[baggageData.fn]
			switch flightData.status {
			case WAITING:
				flightData.waitingBaggage = append(flightData.waitingBaggage, baggageData)
			case BOARDING:
				baggageData.err <- flightData.ac.ProcessBaggage(baggageData.fn, baggageData.Baggage)
			case COMPLETED:
				baggageData.err <- fmt.Errorf("bag cannot be loaded: flight %v already left", baggageData.fn)
			}
			data[baggageData.fn] = flightData

		//only applicable if there is a valid flight
		case <-time.After(time.Until(deadline)):
			if flight != nil {
				flightData := data[flight.Id]

				switch flightData.status {
				case WAITING:
					fmt.Printf("flight %v is ready for boarding\n", flight.Id)

					for _, wp := range flightData.waitingPassengers {
						wp.boardingError <- flightData.ac.Process(*wp.passenger)
					}
					flightData.waitingPassengers = nil

					for _, wb := range flightData.waitingBaggage {
						wb.err <- flightData.ac.ProcessBaggage(wb.fn, wb.Baggage)
					}
					flightData.waitingBaggage = nil

					flightData.status = BOARDING
				case BOARDING:
					fmt.Printf("boarding completed for flight number %s\n", flight.Id)
					flightData.status = COMPLETED
					flightData.boardingCompleted <- true
					currentFlight++
				}
				data[flight.Id] = flightData
			}
		}
	}

}
