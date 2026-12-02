// Komunikacija po protokolu gRPC: strežnik
//
//	strežnik ustvari in vzdržuje shrambo nalog TodoStorage
//	odjemalec (cmd/client) nad shrambo izvaja operacije CRUD
//	datoteka proto/todopb/todo.proto podaja strukturo sporočil gRPC
//
// zaženemo strežnik (iz korena modula)
//
//	go run ./cmd/server [-p vrata]
//
// pri uporabi SLURMa lahko s stikalom --nodelist=[vozlišče] določimo vozlišče, kjer naj se program zažene
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"sync"

	"todo/proto/todopb"
	"todo/storage"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

// nek globalni kanal, ki bo sporočal info o akcijah
// To ni dobro, ker potem 2 odjemalca lahko pride do napak ....
// var eventChannel = make(chan *todopb.TodoEvent, 10)

var kljucavnica sync.Mutex

func main() {
	// preberemo argumente iz ukazne vrstice
	pPtr := flag.Int("p", 9876, "port number")
	flag.Parse()

	// pripravimo strežnik gRPC
	grpcServer := grpc.NewServer()

	// pripravimo strukturo za streženje metod CRUD na shrambi TodoStorage
	crudServer := NewServerCRUD()

	// streženje metod CRUD na shrambi TodoStorage povežemo s strežnikom gRPC
	todopb.RegisterCRUDServer(grpcServer, crudServer)

	// izpišemo ime strežnika
	hostName, err := os.Hostname()
	if err != nil {
		panic(err)
	}
	// odpremo vtičnico
	url := fmt.Sprintf(":%v", *pPtr)
	listener, err := net.Listen("tcp", url)
	if err != nil {
		panic(err)
	}
	fmt.Printf("gRPC server listening at %v%v\n", hostName, url)
	// začnemo s streženjem
	if err := grpcServer.Serve(listener); err != nil {
		panic(err)
	}
}

// struktura za strežnik CRUD za shrambo TodoStorage
type serverCRUD struct {
	todopb.UnimplementedCRUDServer
	todoStore *storage.TodoStorage
	// slovar odprtih kanalov iz funckije Subscribe, vrednosti niso pomemne, zato so prazne strukture
	subChannelMap map[chan *todopb.TodoEvent]struct{}
}

// pripravimo nov strežnik CRUD za shrambo TodoStorage
func NewServerCRUD() *serverCRUD {
	return &serverCRUD{todoStore: storage.NewTodoStorage(), subChannelMap: make(map[chan *todopb.TodoEvent]struct{})}
}


// napake shrambe pretvorimo v standardne napake gRPC
// odjemalec kodo napake prebere s funkcijo status.Code(err)
func toStatus(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, storage.ErrorNotFound):
		return status.Error(codes.NotFound, err.Error())
	default:
		return status.Error(codes.Internal, err.Error())
	}
}

// Vsaka od CRUD in ReadAll funkcij uporablja to funkcijo, da doda trenutni TodoEvent in Akcijo v kanal
func (s *serverCRUD) dodajVKanal(todoEvent *todopb.TodoEvent){
	// kjuc je eden od kanalov v slovarju
	for kljuc,_ := range s.subChannelMap{
		select{
		case kljuc <-todoEvent:
		}
	}
}

// metode strežnika CRUD za shrambo TodoStorage
// odtis metode (argumenti, vrnjene vrednosti) je podan tako, kot zahtevajo paketi, ki jih je ustvaril prevajalnik protoc
// vse metode so samo ovojnice za klic metod v TodoStorage
// metode se izvajajo v okviru omejitev izvajalnega okolja ctx
func (s *serverCRUD) Create(ctx context.Context, in *todopb.Todo) (*emptypb.Empty, error) {
	var ret struct{}
	err := s.todoStore.Create(&storage.Todo{Task: in.Task, Completed: in.Completed}, &ret)
	if err == nil{
		s.dodajVKanal(&todopb.TodoEvent{T: &todopb.Todo{Task: in.Task, Completed: in.Completed}, Action: "create"})
	}
	return &emptypb.Empty{}, toStatus(err)
}

func (s *serverCRUD) Read(ctx context.Context, in *todopb.Todo) (*todopb.TodoStorage, error) {
	dict := make(map[string](storage.Todo))
	err := s.todoStore.Read(&storage.Todo{Task: in.Task, Completed: in.Completed}, &dict)
	pbDict := todopb.TodoStorage{}
	i := 0
	for k, v := range dict {
		pbDict.Todos = append(pbDict.Todos, &todopb.Todo{Task: k, Completed: v.Completed})
		if err == nil{
			s.dodajVKanal(&todopb.TodoEvent{T: pbDict.Todos[i], Action: "read"})
		}
		i++
	}
	return &pbDict, toStatus(err)
}

func (s *serverCRUD) Update(ctx context.Context, in *todopb.Todo) (*emptypb.Empty, error) {
	var ret struct{}
	err := s.todoStore.Update(&storage.Todo{Task: in.Task, Completed: in.Completed}, &ret)
	if err == nil{
		s.dodajVKanal(&todopb.TodoEvent{T: &todopb.Todo{Task: in.Task, Completed: in.Completed}, Action: "update"})
	}
	return &emptypb.Empty{}, toStatus(err)
}

func (s *serverCRUD) Delete(ctx context.Context, in *todopb.Todo) (*emptypb.Empty, error) {
	var ret struct{}
	err := s.todoStore.Delete(&storage.Todo{Task: in.Task, Completed: in.Completed}, &ret)
	if err == nil{
		s.dodajVKanal(&todopb.TodoEvent{T: &todopb.Todo{Task: in.Task, Completed: in.Completed}, Action: "delete"})
	}
	return &emptypb.Empty{}, toStatus(err)
}

func (s *serverCRUD) ReadAll(e *emptypb.Empty, stream grpc.ServerStreamingServer[todopb.Todo]) error {
	dict := make(map[string](storage.Todo))
	if err := s.todoStore.Read(&storage.Todo{}, &dict); err != nil {
		return err
	}
	for _, todo := range dict {
		todoPb := &todopb.Todo{Task: todo.Task, Completed: todo.Completed}
		s.dodajVKanal(&todopb.TodoEvent{T: todoPb, Action: "read all"})
		if err := stream.Send(todoPb); err != nil {
			return err
		}
	}
	return nil
}

// Ti dve funkciji dodata oz odstranita novega naročnika v slovar
func (s *serverCRUD) addSubscriber(subscriberChannel chan *todopb.TodoEvent){
	kljucavnica.Lock()
	s.subChannelMap[subscriberChannel] = struct{}{}
	kljucavnica.Unlock()
}

func (s *serverCRUD) removeSubscriber(subscriberChannel chan *todopb.TodoEvent){
	kljucavnica.Lock()
	delete(s.subChannelMap, subscriberChannel)
	kljucavnica.Unlock()
}

func (s *serverCRUD) Subscribe(e *emptypb.Empty, stream grpc.ServerStreamingServer[todopb.TodoEvent]) error {
	eventChannel := make(chan *todopb.TodoEvent, 5)
	s.addSubscriber(eventChannel)
	// ostranimo naročnika, ko nam ta sporoči stream.Context.Done() in se sproži return (pred tem še odstranimo iz slovarja)
	defer s.removeSubscriber(eventChannel)

	dict := make(map[string](storage.Todo))
	if err := s.todoStore.Read(&storage.Todo{}, &dict); err != nil{
		return err
	}
	for {
		select {
		case <-stream.Context().Done():
			return status.FromContextError(stream.Context().Err()).Err()
		case event, ok:= <- eventChannel:
			if !ok {
				return  nil
			}
			if err := stream.Send(event); err != nil {
				return err
			}
		}
	}
}
