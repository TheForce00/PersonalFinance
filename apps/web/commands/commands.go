package commands

import laravel "go.laravel.com"

var All = []laravel.Command{
	&CreateUser{},
	&SyncPlaid{},
	&SandboxResetLoginPlaid{},
}
