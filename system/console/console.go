// Package console implements the CLI kernel used by the iqro command.
package console

import (
	"context"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

// Command is a CLI command.
type Command struct {
	Name        string
	Description string
	Usage       string
	Run         func(ctx context.Context, kernel *Kernel, args []string) error
}

// Kernel dispatches commands.
type Kernel struct {
	commands map[string]*Command
	Out      io.Writer
	Err      io.Writer
}

// New creates an empty kernel.
func New() *Kernel {
	return &Kernel{commands: map[string]*Command{}, Out: os.Stdout, Err: os.Stderr}
}

// Register adds a command.
func (k *Kernel) Register(command *Command) {
	if command == nil || command.Name == "" {
		return
	}
	k.commands[command.Name] = command
}

// Command looks up a command.
func (k *Kernel) Command(name string) (*Command, bool) {
	command, ok := k.commands[name]
	return command, ok
}

// Commands returns every command sorted by name.
func (k *Kernel) Commands() []*Command {
	out := make([]*Command, 0, len(k.commands))
	for _, command := range k.commands {
		out = append(out, command)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Printf writes to standard output.
func (k *Kernel) Printf(format string, args ...any) { fmt.Fprintf(k.Out, format, args...) }

// Println writes a line to standard output.
func (k *Kernel) Println(args ...any) { fmt.Fprintln(k.Out, args...) }

// Errorf writes to standard error.
func (k *Kernel) Errorf(format string, args ...any) { fmt.Fprintf(k.Err, format, args...) }

// Run executes a command and returns a process exit code.
func (k *Kernel) Run(ctx context.Context, args []string) int {
	if len(args) == 0 || args[0] == "list" || args[0] == "--help" || args[0] == "-h" {
		k.printHelp()
		return 0
	}
	if args[0] == "help" {
		if len(args) > 1 {
			k.printCommand(args[1])
		} else {
			k.printHelp()
		}
		return 0
	}
	command, ok := k.commands[args[0]]
	if !ok {
		k.Errorf("Unknown command %q. Run `iqro list`.\n", args[0])
		return 1
	}
	if len(args) > 1 && (args[1] == "--help" || args[1] == "-h") {
		k.printCommand(command.Name)
		return 0
	}
	if err := command.Run(ctx, k, args[1:]); err != nil {
		k.Errorf("Error: %v\n", err)
		return 1
	}
	return 0
}

func (k *Kernel) printHelp() {
	k.Println("Iqro Framework")
	k.Println("")
	k.Println("Usage: iqro <command> [arguments]")
	k.Println("")
	k.Println("Available commands:")
	for _, command := range k.Commands() {
		k.Printf("  %-22s %s\n", command.Name, command.Description)
	}
	k.Println("")
	k.Println("Use `iqro help <command>` for command usage.")
}

func (k *Kernel) printCommand(name string) {
	command, ok := k.commands[name]
	if !ok {
		k.Errorf("Unknown command %q.\n", name)
		return
	}
	k.Println(command.Name)
	k.Println("")
	k.Println(command.Description)
	if command.Usage != "" {
		k.Println("")
		k.Println("Usage: " + command.Usage)
	}
}

// Arg returns a positional argument after flags have been stripped, or "".
func Arg(args []string, index int) string {
	positional := []string{}
	for _, argument := range args {
		if strings.HasPrefix(argument, "-") {
			continue
		}
		positional = append(positional, argument)
	}
	if index < len(positional) {
		return positional[index]
	}
	return ""
}

// Flag returns the value of --name=value or --name value.
func Flag(args []string, name, fallback string) string {
	prefix := "--" + name
	for index, argument := range args {
		if argument == prefix && index+1 < len(args) {
			return args[index+1]
		}
		if strings.HasPrefix(argument, prefix+"=") {
			return strings.TrimPrefix(argument, prefix+"=")
		}
	}
	return fallback
}

// HasFlag reports whether --name is present.
func HasFlag(args []string, name string) bool {
	prefix := "--" + name
	for _, argument := range args {
		if argument == prefix || strings.HasPrefix(argument, prefix+"=") {
			return true
		}
	}
	return false
}
