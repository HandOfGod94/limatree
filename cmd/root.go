package cmd

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var configFilePathFlagValue string

var rootCommand = &cobra.Command{
	Use:   "limatree",
	Short: "Lima CoW forks of a warmed machine, for true parallel agent workspaces",
	RunE: func(executingCommand *cobra.Command, arguments []string) error {
		return executingCommand.Help()
	},
	PersistentPreRunE: func(executingCommand *cobra.Command, arguments []string) error {
		if executingCommandDoesNotReadLimatreeConfigFile(executingCommand) {
			return nil
		}
		return readLimatreeConfigFileIntoViper(executingCommand)
	},
}

func Execute() {
	if err := rootCommand.Execute(); err != nil {
		os.Exit(1)
	}
}

func init() {
	rootCommand.PersistentFlags().StringVar(&configFilePathFlagValue, "config", "", "path to the limatree config file")
}

func readLimatreeConfigFileIntoViper(executingCommand *cobra.Command) error {
	viper.SetEnvPrefix("LIMATREE")
	viper.AutomaticEnv()

	if configFilePathFlagValue != "" {
		viper.SetConfigFile(configFilePathFlagValue)
	} else {
		viper.SetConfigName("limatree")
		viper.SetConfigType("yaml")
		viper.AddConfigPath(".")
	}

	if err := viper.BindPFlag("config", executingCommand.Root().PersistentFlags().Lookup("config")); err != nil {
		return fmt.Errorf("bind --config flag into Viper: %w", err)
	}

	if err := viper.ReadInConfig(); err != nil {
		var configFileNotFoundError viper.ConfigFileNotFoundError
		if errors.As(err, &configFileNotFoundError) {
			return nil
		}
		return fmt.Errorf("read limatree config file into Viper: %w", err)
	}

	return nil
}

func executingCommandDoesNotReadLimatreeConfigFile(executingCommand *cobra.Command) bool {
	executingCommandPath := executingCommand.CommandPath()
	if executingCommandPath == "limatree help" || executingCommandPath == "limatree init" || executingCommandPath == "limatree version" {
		return true
	}
	return strings.HasPrefix(executingCommandPath, "limatree completion")
}
