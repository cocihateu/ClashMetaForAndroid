package main

//#include "bridge.h"
import "C"

import (
	"strings"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/metacubex/mihomo/log"
)

type message struct {
	Level   string `json:"level"`
	Message string `json:"message"`
	Time    int64  `json:"time"`
}

var (
	logcatLevel       atomic.Int32
	logcatSubscribers atomic.Int32
)

func currentLogcatLevel() log.LogLevel {
	return log.LogLevel(logcatLevel.Load())
}

func init() {
	logcatLevel.Store(int32(log.WARNING))

	go func() {
		sub := log.Subscribe()
		defer log.UnSubscribe(sub)

		for msg := range sub {
			cPayload := C.CString(msg.Payload)

			switch msg.LogLevel {
			case log.INFO:
				C.log_info(cPayload)
			case log.ERROR:
				C.log_error(cPayload)
			case log.WARNING:
				C.log_warn(cPayload)
			case log.DEBUG:
				C.log_debug(cPayload)
			case log.SILENT:
				C.log_verbose(cPayload)
			}
		}
	}()
}

//export setLogcatLevel
func setLogcatLevel(level C.c_string) {
	if level == nil {
		return
	}

	parsed, ok := log.LogLevelMapping[strings.ToLower(C.GoString(level))]
	if !ok {
		return
	}

	prev := logcatLevel.Swap(int32(parsed))
	if prev != int32(parsed) && parsed != log.SILENT && logcatSubscribers.Load() > 0 {
		log.Infoln("[APP] Logcat level: %s", parsed.String())
	}
}

//export subscribeLogcat
func subscribeLogcat(remote unsafe.Pointer) {
	sub := log.Subscribe()
	logcatSubscribers.Add(1)

	go func(remote unsafe.Pointer) {
		defer logcatSubscribers.Add(-1)
		defer log.UnSubscribe(sub)

		for msg := range sub {
			lvl := currentLogcatLevel()
			if lvl == log.SILENT {
				continue
			}
			if msg.LogLevel < lvl && !strings.HasPrefix(msg.Payload, "[APP] Logcat level:") {
				continue
			}

			rMsg := &message{
				Level:   msg.LogLevel.String(),
				Message: msg.Payload,
				Time:    time.Now().UnixNano() / 1000 / 1000,
			}

			if C.logcat_received(remote, marshalJson(rMsg)) != 0 {
				C.release_object(remote)

				log.Debugln("Logcat subscriber closed")

				break
			}
		}
	}(remote)

	if lvl := currentLogcatLevel(); lvl != log.SILENT {
		log.Infoln("[APP] Logcat level: %s", lvl.String())
	}
}
