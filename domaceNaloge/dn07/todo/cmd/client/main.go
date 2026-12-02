// Komunikacija po protokolu gRPC: odjemalec
//
// zaženemo enega ali več odjemalcev (iz korena modula)
//
//	go run ./cmd/client -s [ime strežnika] -p [vrata]
//
// za [ime strežnika] in [vrata] vpišemo vrednosti, ki jih izpiše strežnik ob zagonu
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"time"

	"todo/proto/todopb"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

func zazeniAkcije(grpcClient todopb.CRUDClient, cancelSub context.CancelFunc){
	defer cancelSub() // bomo na koncu akcij preklicali kontekst, da nas bo server odjavil


	// pripravimo strukture, ki jih uporabljamo kot argumente pri klicu oddaljenih metod
	lecturesCreate := todopb.Todo{Task: "predavanja", Completed: false}
	lecturesUpdate := todopb.Todo{Task: "predavanja", Completed: true}
	homeworkCreate := todopb.Todo{Task: "domača naloga", Completed: true} // dodamo domačo nalogo
	practicals := todopb.Todo{Task: "vaje", Completed: false}
	readAll := todopb.Todo{Task: "", Completed: false}

	// Za vsako akcijo naredimo tole
	contextCRUD, cancel := context.WithTimeout(context.Background(), time.Second)
	// ustvarimo zapis
	fmt.Print("1. Create: ")
	if _, err := grpcClient.Create(contextCRUD, &lecturesCreate); err != nil {
		panic(err)
	}
	fmt.Println("done")
	cancel()

	time.Sleep(1 * time.Second)

	contextCRUD, cancel = context.WithTimeout(context.Background(), time.Second)
	// preberemo en zapis
	fmt.Print("2. Read 1: ")
	if response, err := grpcClient.Read(contextCRUD, &lecturesCreate); err == nil {
		fmt.Println(response.Todos, ": done")
	} else {
		panic(err)
	}
	cancel()

	time.Sleep(1 * time.Second)

	contextCRUD, cancel = context.WithTimeout(context.Background(), time.Second)
	// ustvarimo zapis
	fmt.Print("3. Create: ")
	if _, err := grpcClient.Create(contextCRUD, &practicals); err != nil {
		panic(err)
	}
	fmt.Println("done")
	cancel()

	time.Sleep(1 * time.Second)

	contextCRUD, cancel = context.WithTimeout(context.Background(), time.Second)
	// preberemo vse zapise
	fmt.Print("4. Read *: ")
	if response, err := grpcClient.Read(contextCRUD, &readAll); err == nil {
		fmt.Println(response.Todos, ": done")
	} else {
		panic(err)
	}
	cancel()

	time.Sleep(1 * time.Second)

	contextCRUD, cancel = context.WithTimeout(context.Background(), time.Second)
	// posodobimo zapis
	fmt.Print("5. Update: ")
	if _, err := grpcClient.Update(contextCRUD, &lecturesUpdate); err != nil {
		panic(err)
	}
	fmt.Println("done")
	cancel()

	time.Sleep(1 * time.Second)

	contextCRUD, cancel = context.WithTimeout(context.Background(), time.Second)
	// izbrišemo zapis
	fmt.Print("6. Delete: ")
	if _, err := grpcClient.Delete(contextCRUD, &practicals); err != nil {
		panic(err)
	}
	fmt.Println("done")
	cancel()

	time.Sleep(1 * time.Second)

	contextCRUD, cancel = context.WithTimeout(context.Background(), time.Second)
	// ponovno izbrišemo isti zapis - ker ne obstaja več, pričakujemo napako NotFound
	fmt.Print("7. Delete (neobstoječ zapis): ")
	if _, err := grpcClient.Delete(contextCRUD, &practicals); status.Code(err) == codes.NotFound {
		fmt.Println(status.Convert(err).Message(), ": done")
	} else {
		panic(fmt.Sprintf("pričakovali smo napako NotFound, dobili pa: %v", err))
	}
	cancel()

	time.Sleep(1 * time.Second)

	contextCRUD, cancel = context.WithTimeout(context.Background(), time.Second)
	fmt.Print("8. Create: ")
	if _, err := grpcClient.Create(contextCRUD, &homeworkCreate); err != nil {
		panic(err)
	}
	fmt.Println("done")
	cancel()

	time.Sleep(1 * time.Second)

	contextCRUD, cancel = context.WithTimeout(context.Background(), time.Second)
	// preberemo vse zapise prek toka
	fmt.Println("9. Read *:")
	if stream, err := grpcClient.ReadAll(contextCRUD, &emptypb.Empty{}); err == nil {
		for {
			todo, err := stream.Recv()
			if err == io.EOF {
				break
			}
			if err != nil {
				panic(err)
			}
			fmt.Printf("%v\n", todo)
		}
	} else {
		panic(err)
	}
	fmt.Println("done")
	cancel()
}


/*
Dodal sem še zastavico g (za generacijo akcij),
ki je privzeto nastavljena na 1, torej generira akcije.
Če pa želimo le poslušati akcije na strežniku, pa
nastavimo -g=0, da smo samo naročeni, akcij pa ne generiramo.

*/

func main() {
	// preberemo argumente iz ukazne vrstice
	sPtr := flag.String("s", "localhost", "server name")
	pPtr := flag.Int("p", 9876, "port number")
	generirajAkcije := flag.Int("g", 1, "generate actions")
	flag.Parse()

	// vzpostavimo povezavo s strežnikom
	url := fmt.Sprintf("%v:%v", *sPtr, *pPtr)
	fmt.Printf("gRPC client connecting to %v\n", url)
	conn, err := grpc.NewClient(url, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		panic(err)
	}
	defer conn.Close()

	// izvajalno okolje za Subscribe
	contextCRUDSub, cancelSub := context.WithCancel(context.Background())
	defer cancelSub()

	// vzpostavimo vmesnik gRPC
	grpcClient := todopb.NewCRUDClient(conn)

	if(*generirajAkcije == 1){
		go zazeniAkcije(grpcClient, cancelSub)
	}

	fmt.Println("Subscribed succesfully!:")
	if stream, err := grpcClient.Subscribe(contextCRUDSub, &emptypb.Empty{}); err == nil {
		for {
			todoEvent, err := stream.Recv()
			if(err == io.EOF){
				break
			}
			if(status.Code(err) == codes.Canceled){
				break
			}
			if(err != nil){
				panic(err)
			}
			fmt.Printf("\n------\nEVENT: %s: %v\n------\n",  todoEvent.Action, todoEvent.T)
		}
	} else {
		panic(err)
	}
}
