package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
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
	PrevTime time.Time
	Data map[string]float64
	mu sync.Mutex	
	Date string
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
	state := State{
		CurrentWindow: currentWindow,
		PrevWindow: currentWindow,
		PrevTime: time.Now(),
		mu: sync.Mutex{},
		Date: time.Now().Format("01-02-2006"),
	}

	data, err := loadData()
	if err != nil {
		fmt.Printf("Failed to load data: %v\n", err)
		return
	}
	state.Data = data
	go startTicker(&state)

	for {
		response, err := reader.ReadString('\n')
		if err != nil {
			fmt.Printf("Failed to read from Hyprland socket: %v\n", err)
			return
		}
		if strings.HasPrefix(response, "activewindow>>") {
			// clculating time diff
			state.mu.Lock()
			
			dateCheck(&state)


			timeDiff := time.Since(state.PrevTime)
			
			// getting the current window
			name := strings.Split(response, ">>")[1]
			state.CurrentWindow = strings.Split(name, ",")[0]
			if state.CurrentWindow == "" {state.CurrentWindow = "Idle"}
			fmt.Printf("Used %s for %v and switched to %s\n", state.PrevWindow, timeDiff, state.CurrentWindow)
			

			// updating data if the window has changed 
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
		safeSave(state.Data)
		fmt.Println("Data saved")
		state.mu.Unlock()
	}
}


func safeSave(data map[string]float64) error {
	XDG_DATA_HOME := os.Getenv("XDG_DATA_HOME")
	if XDG_DATA_HOME == "" {
		return fmt.Errorf("XDG_DATA_HOME not set")
	}

	date := time.Now().Format("01-02-2006")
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
		safeSave(state.Data)
		state.Data = make(map[string]float64)
		state.Date = time.Now().Format("01-02-2006")
		fmt.Println("New day, data reset")
	}
}