package console

import (
	"fmt"
	"log/slog"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"weak"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/logging"
)

var consoles = map[*engine.Host]*Console{}

type Console struct {
	// cmds maps entire paths (ex "cvar get", including the whitespace) to a
	// ConsoleCommand object.
	cmds map[string]ConsoleCommand
	// paths maps keywords that form valid commands For example:
	// registering "cvar set" and "cvar get" would map "get" and "set"
	// to the "cvar" keyword. This (theoretically, it's not implemented yet)
	// makes automomplete a bit easier to implement, and allows the tokenizer to
	// automatically figure out whether or not a command token is intended to be
	// interpreted as a parameter for a command or as part of the command path
	// itself.
	paths      map[string][]string
	host       weak.Pointer[engine.Host]
	scrollback uint16
	messages   []LogEntry
	recallIdx  uint16
	recall     []string
	mutex      sync.Mutex
	evt        logging.Event
	evtids     [3]logging.EventId
	messenger  func(lvl LogLevel, input string) *LogEntry
}

type ConsoleCommand struct {
	action any
	desc   func() string
}

func For(host *engine.Host) *Console {
	c, ok := consoles[host]
	if ok {
		return c
	}
	c = initialize(host)
	consoles[host] = c
	host.OnClose.Add(func() {
		if console, ok := consoles[host]; ok {
			takedown(console, host)
			delete(consoles, host)
		}
	})
	return c
}

func initialize(host *engine.Host) *Console {
	console := &Console{
		host:       weak.Make(host),
		cmds:       make(map[string]ConsoleCommand),
		paths:      make(map[string][]string),
		scrollback: 64,
	}
	console.evtids[LogLevelInfo] = host.LogStream.OnInfo.Add(func(msg string) {
		console.ParseNewLogMessage(LogLevelInfo, msg)
	})
	console.evtids[LogLevelWarn] = host.LogStream.OnWarn.Add(func(msg string, trace []string) {
		console.ParseNewLogMessage(LogLevelWarn, msg)
	})
	console.evtids[LogLevelError] = host.LogStream.OnError.Add(func(msg string, trace []string) {
		console.ParseNewLogMessage(LogLevelError, msg)
	})

	slog.Info("Subscribed a new console to slog")
	console.registerDefaults()
	return console
}

func takedown(console *Console, host *engine.Host) {
	host.LogStream.OnInfo.Remove(console.evtids[LogLevelInfo])
	host.LogStream.OnWarn.Remove(console.evtids[LogLevelWarn])
	host.LogStream.OnError.Remove(console.evtids[LogLevelError])
}

func (c *Console) Execute(command string) {
	if len(command) <= 0 {
		return
	}
	if c.recall == nil {
		c.recall = make([]string, 64)
	}
	c.recall = append(c.recall, command)
	c.recallIdx = 0
	if len(c.recall) > 64 {
		c.recall = c.recall[len(c.recall)-64:]
	}
	command = strings.TrimSpace(strings.ToLower(command))
	tokens := strings.Split(command, " ")
	if len(tokens) <= 0 {
		return
	}
	for _, token := range tokens {
		token = strings.TrimSpace(token)
	}
	var acc strings.Builder
	for x, token := range tokens {
		acc.WriteString(token)
		if len(token) <= 0 {
			continue
		}
		cmd, ok := c.cmds[acc.String()]
		if ok {
			slog.Info("$ECH> " + command)
			cmd.run(tokens[x+1:])
			return
		}
		_, hasNext := c.paths[token]
		if !hasNext {
			break
		}
		acc.WriteString(" ")
	}
	slog.Error("No such command '" + acc.String() + "'")
}

func (c *Console) ForgetRecall() {
	c.recallIdx = 0
	c.recall = nil
}

func (c *Console) RecallPrevious() string {
	if c.recall == nil {
		return ""
	}
	if c.recallIdx >= uint16(len(c.recall)) {
		return c.recall[len(c.recall)-1]
	}
	c.recallIdx++
	return c.recall[len(c.recall)-int(c.recallIdx)]
}

func (c *Console) RecallNext() string {
	if c.recall == nil {
		return ""
	}
	if c.recallIdx <= 0 {
		return c.recall[0]
	}
	c.recallIdx--
	return c.recall[len(c.recall)-int(c.recallIdx)]
}

func (c *Console) Host() *engine.Host {
	return c.host.Value()
}

func (c *Console) RegisterCommand(path string, desc string, action any) {
	err := c.registerCommandImpl(path, desc, action)
	if err != nil {
		slog.Error(fmt.Sprintf("Failed to register command '%s' - %s", path, err.Error()))
		return
	}
	slog.Debug(fmt.Sprintf("Registered command '%s'", path))
}

func (c *Console) registerCommandImpl(path string, desc string, action any) error {
	fn := reflect.TypeOf(action)
	if fn == nil {
		return fmt.Errorf("the supplied action must be a function! (got nil!)")
	}
	if fn == nil || fn.Kind() != reflect.Func {
		return fmt.Errorf("the supplied action must be a function! (got %s)", fn.Kind())
	}
	if fn.NumOut() != 1 && !fn.Out(0).Implements(reflect.TypeFor[error]()) {
		return fmt.Errorf("the supplied function must return exactly one error!")
	}
	if fn.NumIn() != 1 && !fn.In(0).AssignableTo(reflect.TypeFor[ConsoleCommand]()) {
		return fmt.Errorf("the supplied function's first input argument must be a ConsoleCommand object!")
	}
	for x := 1; x < fn.NumIn(); x++ {
		param := fn.In(x)
		switch param.Kind() {
		case reflect.String, reflect.Int, reflect.Int64,
			reflect.Float32, reflect.Float64, reflect.Bool:
			continue
		default:
			return fmt.Errorf("unsupported type %s", param)
		}
	}
	path = strings.TrimSpace(strings.ToLower(path))
	if strings.ContainsFunc(path, func(r rune) bool {
		return (r < 'a' || r > 'z') && r != ' '
	}) {
		return fmt.Errorf("the supplied path contains invalid characters! (expected a-z)")
	}
	if len(path) <= 1 {
		return fmt.Errorf("the supplied path must be at least two characters long!")
	}
	out := ConsoleCommand{action: action}
	desc = strings.TrimSpace(desc)
	if len(desc) <= 0 {
		desc = "No description provided."
	}
	c.cmds[path] = out
	tokens := strings.Split(path, " ")
	if len(tokens) <= 1 {
		return nil
	}
	for x := 1; x < len(tokens); x++ {
		preex, ok := c.paths[tokens[x-1]]
		if ok {
			preex = append(preex, tokens[x])
		} else {
			preex = make([]string, 1)
			preex[0] = tokens[x]
			c.paths[tokens[x-1]] = preex
		}
	}
	return nil
}

func (cc *ConsoleCommand) run(varargs []string) {
	fn := reflect.ValueOf(cc.action)
	fnType := fn.Type()
	if len(varargs) != fnType.NumIn()-1 {
		slog.Error(fmt.Sprintf("Expected %d arguments, got %d", fnType.NumIn(), len(varargs)))
		return
	}
	args := make([]reflect.Value, fnType.NumIn())
	args[0] = reflect.ValueOf(*cc)
	for x, arg := range varargs {
		paramType := fnType.In(x + 1)
		value := reflect.New(paramType)
		if err := parseArgument(arg, value.Interface()); err != nil {
			slog.Error(fmt.Sprintf("Argument %d: %s", x+1, err.Error()))
			return
		}
		args[x+1] = value.Elem()
	}
	results := fn.Call(args)
	if len(results) > 0 && !results[len(results)-1].IsNil() {
		err := results[len(results)-1].Interface().(error)
		slog.Error(err.Error())
	}
}

func parseArgument(input string, target any) error {
	switch ptr := target.(type) {
	case *string:
		*ptr = input
	case *int:
		v, err := strconv.Atoi(input)
		if err != nil {
			return fmt.Errorf("Value '%s' cannot be parsed as an integer", input)
		}
		*ptr = v
	case *float64:
		v, err := strconv.ParseFloat(input, 64)
		if err != nil {
			return fmt.Errorf("Value '%s' cannot be parsed as a float", input)
		}
		*ptr = v
	case *float32:
		v, err := strconv.ParseFloat(input, 32)
		if err != nil {
			return fmt.Errorf("Value '%s' cannot be parsed as a float", input)
		}
		*ptr = float32(v)
	case *bool:
		v, err := strconv.ParseBool(input)
		if err != nil {
			return fmt.Errorf("Value '%s' cannot be parsed as a bool", input)
		}
		*ptr = v
	default:
		panic("Failed to parse argument - Unhandled argument type '" + reflect.TypeOf(target).Name() + "'")
	}
	return nil
}
