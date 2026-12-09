//go:build windows

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/debug"
	"golang.org/x/sys/windows/svc/mgr"
)

const (
	serviceName = "MESServer"
	serviceDesc = "MES: ishlab chiqarish nazorati serveri (API, web, jonli panel, Telegram, zaxira)"
)

func isWindowsService() bool {
	ok, err := svc.IsWindowsService()
	return err == nil && ok
}

type winSvc struct{}

func (winSvc) Execute(_ []string, req <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	const accepted = svc.AcceptStop | svc.AcceptShutdown
	status <- svc.Status{State: svc.StartPending}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- run(ctx, false) }()
	status <- svc.Status{State: svc.Running, Accepts: accepted}
	for {
		select {
		case c := <-req:
			switch c.Cmd {
			case svc.Interrogate:
				status <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				status <- svc.Status{State: svc.StopPending}
				cancel()
				select {
				case <-done:
				case <-time.After(25 * time.Second):
				}
				return false, 0
			}
		case err := <-done:
			// server o'zi to'xtadi (masalan, port band yoki sozlama xatosi): xato kodi bilan chiqamiz, SCM qayta ishga tushiradi
			cancel()
			if err != nil {
				return true, 1
			}
			return false, 0
		}
	}
}

func runService() {
	if err := svc.Run(serviceName, winSvc{}); err != nil {
		writeStartupError(err)
		os.Exit(1)
	}
}

func runServiceDebug() {
	if err := debug.Run(serviceName, winSvc{}); err != nil {
		fmt.Fprintln(os.Stderr, "Xato:", err)
		os.Exit(1)
	}
}

// queryStatus administrator huquqisiz ham xizmat holatini o'qiydi.
func queryStatus() error {
	h, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return err
	}
	defer windows.CloseServiceHandle(h)
	name, _ := windows.UTF16PtrFromString(serviceName)
	sh, err := windows.OpenService(h, name, windows.SERVICE_QUERY_STATUS)
	if err != nil {
		fmt.Println("Xizmat o'rnatilmagan.")
		return nil
	}
	defer windows.CloseServiceHandle(sh)
	var st windows.SERVICE_STATUS
	if err := windows.QueryServiceStatus(sh, &st); err != nil {
		return err
	}
	names := map[uint32]string{windows.SERVICE_STOPPED: "to'xtagan", windows.SERVICE_START_PENDING: "ishga tushmoqda", windows.SERVICE_STOP_PENDING: "to'xtamoqda", windows.SERVICE_RUNNING: "ISHLAYAPTI"}
	fmt.Println("Xizmat holati:", names[st.CurrentState])
	return nil
}

func serviceCommand(cmd string, args []string) error {
	if cmd == "status" {
		return queryStatus()
	}
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("xizmatlar boshqaruviga ulanib bo'lmadi (administrator sifatida ishga tushiring): %w", err)
	}
	defer m.Disconnect()

	switch cmd {
	case "install":
		return installService(m, args)
	case "uninstall":
		s, err := m.OpenService(serviceName)
		if err != nil {
			return fmt.Errorf("xizmat topilmadi: %w", err)
		}
		defer s.Close()
		_, _ = s.Control(svc.Stop)
		if err := s.Delete(); err != nil {
			return err
		}
		fmt.Println("Xizmat o'chirildi.")
		return nil
	case "start":
		s, err := m.OpenService(serviceName)
		if err != nil {
			return fmt.Errorf("xizmat topilmadi (avval install): %w", err)
		}
		defer s.Close()
		if err := s.Start(); err != nil {
			return err
		}
		fmt.Println("Xizmat ishga tushirildi.")
		return nil
	case "stop":
		s, err := m.OpenService(serviceName)
		if err != nil {
			return fmt.Errorf("xizmat topilmadi: %w", err)
		}
		defer s.Close()
		if _, err := s.Control(svc.Stop); err != nil {
			return err
		}
		fmt.Println("Xizmat to'xtatildi.")
		return nil
	}
	return errors.New("noma'lum buyruq")
}

// postgresServices o'rnatilgan PostgreSQL xizmatlari (MES shularga bog'lanadi: server yoqilganda baza avval ishga tushadi).
func postgresServices(m *mgr.Mgr) []string {
	names, err := m.ListServices()
	if err != nil {
		return nil
	}
	var out []string
	for _, n := range names {
		if strings.HasPrefix(strings.ToLower(n), "postgresql") {
			out = append(out, n)
		}
	}
	return out
}

func installService(m *mgr.Mgr, args []string) error {
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	user := fs.String("user", "", "xizmat akkaunti (standart: LocalSystem); printerlar shu akkaunt uchun ko'rinishi kerak")
	pass := fs.String("pass", "", "akkaunt paroli")
	if err := fs.Parse(args); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if s, err := m.OpenService(serviceName); err == nil {
		s.Close()
		return errors.New("xizmat allaqachon o'rnatilgan (avval: server.exe uninstall)")
	}
	deps := postgresServices(m)
	s, err := m.CreateService(serviceName, exe, mgr.Config{
		DisplayName:      "MES server",
		Description:      serviceDesc,
		StartType:        mgr.StartAutomatic,
		DelayedAutoStart: true,
		Dependencies:     deps,
		ServiceStartName: *user,
		Password:         *pass,
	})
	if err != nil {
		return err
	}
	defer s.Close()
	// ishdan chiqsa (qulash, xato bilan to'xtash) 5 s, 10 s, 30 s dan keyin avtomatik qayta ishga tushadi
	if err := s.SetRecoveryActions([]mgr.RecoveryAction{
		{Type: mgr.ServiceRestart, Delay: 5 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 10 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 30 * time.Second},
	}, 86400); err != nil {
		fmt.Println("Ogohlantirish: qayta ishga tushirish qoidalarini o'rnatib bo'lmadi:", err)
	}
	fmt.Println("Xizmat o'rnatildi:", serviceName)
	if len(deps) > 0 {
		fmt.Println("PostgreSQL xizmatiga bog'landi:", strings.Join(deps, ", "))
	} else {
		fmt.Println("Ogohlantirish: PostgreSQL xizmati topilmadi, bog'lanish o'rnatilmadi.")
	}
	fmt.Println("Ishga tushirish: server.exe start")
	return nil
}
