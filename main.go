package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Data struct {
	Class string `json:"class"`
}
type State struct {
	CurrentWindow string
	PrevWindow string 
	PrevTime time.Time // Stores the time when the last window switch occurred or time ticked
	Data map[string]float64 // Stores the time spent on each window for the current day
	mu sync.Mutex	
	Date string // Stores the Start Date of the data, used for resetting at midnight
}

func main() {
	xdg := os.Getenv("XDG_RUNTIME_DIR")
	hyprlandSocket := os.Getenv("HYPRLAND_INSTANCE_SIGNATURE")

	if xdg == "" || hyprlandSocket == "" {
		fmt.Println("XDG_RUNTIME_DIR or HYPRLAND_INSTANCE_SIGNATURE environment variable is not set.")
		return
	}

	// Live Events
	socketPath := fmt.Sprintf("%s/hypr/%s/.socket2.sock", xdg, hyprlandSocket)
	connection, err := net.Dial("unix", socketPath)

	currentWindow, err2 := getActiveWindow(xdg, hyprlandSocket)

	if err != nil || err2 != nil {
		fmt.Printf("Failed to connect to Hyprland socket: %v\n", err)
		return
	}

	reader := bufio.NewReader(connection)
	
	state := start(currentWindow)
	if state == nil {
		fmt.Printf("Failed to initialize state.\n")
		return
	}

	for {
		response, err := reader.ReadString('\n')
		if err != nil {
			fmt.Printf("Failed to read from Hyprland socket: %v\n", err)
			return
		}
		if strings.HasPrefix(response, "activewindow>>") {
			// clculating time diff
			state.mu.Lock()
			
			dateCheck(state) // 


			timeDiff := time.Since(state.PrevTime)
			
			// getting the current window
			name := strings.Split(response, ">>")[1]
			state.CurrentWindow = strings.Split(name, ",")[0]
			if state.CurrentWindow == "" {state.CurrentWindow = "Idle"}
			fmt.Printf("Used %s for %v and switched to %s\n", state.PrevWindow, timeDiff, state.CurrentWindow)
			

			// updating data only if the window has changed to avoid counting time when the user is idle or using the same window for a long time , that will be taken care of by the ticker 
			if state.CurrentWindow != state.PrevWindow {
				state.Data[state.PrevWindow] += timeDiff.Seconds()
				state.PrevTime = time.Now()
				state.PrevWindow = state.CurrentWindow
			}
			state.mu.Unlock()
		}
	}
}

func getActiveWindow(XDG_RUNTIME_DIR string, HYPRLAND_INSTANCE_SIGNATURE string) (string, error) {
	socketPath2 := fmt.Sprintf("%s/hypr/%s/.socket.sock", XDG_RUNTIME_DIR, HYPRLAND_INSTANCE_SIGNATURE)
	connection2, err2 := net.Dial("unix", socketPath2)

	if err2 != nil {
		return "", fmt.Errorf("Failed to connect to Hyprland socket: %v", err2)
	}

	defer connection2.Close()
	_, err := connection2.Write([]byte("j/activewindow"))

	if err != nil {
		return "", fmt.Errorf("Failed to write to Hyprland socket: %v", err)
	}

	resp, err := io.ReadAll(connection2)
	if err != nil {
		return "", fmt.Errorf("Failed to read from Hyprland socket: %v", err)
	}
	var d Data
	err = json.Unmarshal(resp, &d)
	if err != nil {
		return "", fmt.Errorf("JSON error: %v", err)
	}
	return d.Class, nil
}

func loadData() (map[string]float64, error) {
	XDG_DATA_HOME := os.Getenv("XDG_DATA_HOME")
	if XDG_DATA_HOME == "" {
		return nil, fmt.Errorf("XDG_DATA_HOME not set")
	}

	date := time.Now().Format("01-02-2006")
	todayData := filepath.Join(XDG_DATA_HOME, "hyprland-wellbeing", date+".json")

	// Ensure directory exists
	err := os.MkdirAll(filepath.Dir(todayData), 0755)
	if err != nil {
		return nil, err
	}

	// Check file existence
	_, err = os.Stat(todayData)
	if os.IsNotExist(err) {
		// Create empty file
		err = os.WriteFile(todayData, []byte("{}"), 0644)
		if err != nil {
			return nil, err
		}
		return make(map[string]float64), nil
	}

	// Read file
	dataBytes, err := os.ReadFile(todayData)
	if err != nil {
		return nil, err
	}

	// Handle empty file
	if len(dataBytes) == 0 {
		return make(map[string]float64), nil
	}

	// Unmarshal
	data := make(map[string]float64)
	err = json.Unmarshal(dataBytes, &data)
	if err != nil {
		return nil, err
	}

	return data, nil
}


func startTicker(state *State) {
	writeTicker :=  time.NewTicker(10 * time.Second)
	defer writeTicker.Stop()

	for range writeTicker.C {
		state.mu.Lock()
		dateCheck(state)
		currentTime := time.Now()
		timeDiff := currentTime.Sub(state.PrevTime)
		state.Data[state.CurrentWindow] += timeDiff.Seconds()
		state.PrevTime = currentTime
		snapshot := make(map[string]float64)
		maps.Copy(snapshot,state.Data)
		state.mu.Unlock()
		fmt.Println("Data saved")
		safeSave(snapshot,"")
	}
}


func safeSave(data map[string]float64, saveDate string) error {
	XDG_DATA_HOME := os.Getenv("XDG_DATA_HOME")
	if XDG_DATA_HOME == "" {
		return fmt.Errorf("XDG_DATA_HOME not set")
	}

	if saveDate == "" {
		saveDate = time.Now().Format("01-02-2006")
	}
	date := saveDate
	todayData := filepath.Join(XDG_DATA_HOME, "hyprland-wellbeing", date+".json")
	tempFile, err := os.CreateTemp(filepath.Dir(todayData), "temp*.json")
	if err != nil {
		return err
	}
	tempPath := tempFile.Name()
	
	enc := json.NewEncoder(tempFile)
	enc.SetIndent("", "  ")
	err = enc.Encode(data)

	if err != nil {
		tempFile.Close()
		os.Remove(tempFile.Name())
		return err
	}

	err = tempFile.Sync()
	if err != nil {
		tempFile.Close()
		os.Remove(tempFile.Name())
		return err
	}

	err = tempFile.Close()
	if err != nil {
		os.Remove(tempFile.Name())
		return err
	}

	err = os.Rename(tempPath,todayData)
	if err != nil {
		os.Remove(tempFile.Name())
		return err
	}

	return nil

	
}

func dateCheck(state *State) {
	if state.Date != time.Now().Format("01-02-2006") {
		safeSave(state.Data,state.Date) // save the data of the previous day before resetting
		state.Data = make(map[string]float64)
		state.Date = time.Now().Format("01-02-2006")
		state.PrevTime = time.Now()
		fmt.Println("New day, data reset")
	}
}

func start(currentWindow string)(*State) {
	state := &State{
		CurrentWindow: currentWindow,
		PrevWindow: currentWindow,
		PrevTime: time.Now(),
		mu: sync.Mutex{},
		Date: time.Now().Format("01-02-2006"),
	}

	data, err := loadData()
	if err != nil {
		fmt.Printf("Failed to load data: %v\n", err)
		return nil
	}
	state.Data = data
	go startTicker(state)
	return state
}