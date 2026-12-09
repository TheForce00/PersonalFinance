package commands

import (
	"context"
	"flag"
	"strings"

	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"

	"app/groups"
	"app/models"
)

// CreateUser creates a user and a new user group with that user as owner.
// It is the bootstrap path for the first account; later users join through
// invitations.
type CreateUser struct {
	name     string
	email    string
	password string
}

func (*CreateUser) Name() string { return "user:create" }
func (*CreateUser) Description() string {
	return "Create a user who owns a new user group"
}

func (cmd *CreateUser) Flags(flags *flag.FlagSet) {
	flags.StringVar(&cmd.name, "name", "", "The user's `name` (prompted when missing)")
	flags.StringVar(&cmd.email, "email", "", "The user's email `address` (prompted when missing)")
	flags.StringVar(&cmd.password, "password", "", "The `password`; leave it out to be prompted, which keeps it out of your shell history")
}

// newUser validates the command's input with the same rules a form would use.
type newUser struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (f *newUser) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255), model.Unique[models.User]()),
		rule.Field(&f.Password, rule.Required, rule.Password, hash.Password),
	)
}

func (cmd *CreateUser) Run(ctx context.Context, c *console.Console) error {
	input, err := cmd.ask(ctx, c)
	if err != nil {
		return err
	}

	failed, err := validation.Validate(ctx, &input)
	if err != nil {
		return err
	}
	if len(failed) > 0 {
		for _, messages := range failed.All() {
			for _, message := range messages {
				c.Error(message)
			}
		}

		return console.Exit(1)
	}

	hashed, err := hash.Make(ctx, input.Password)
	if err != nil {
		return err
	}

	user, err := db.TransactionValue(ctx, func(ctx context.Context) (models.User, error) {
		user := models.User{Name: input.Name, Email: input.Email, Password: hashed}
		if err := model.Create(ctx, &user); err != nil {
			return models.User{}, err
		}

		_, err := groups.CreateForUser(ctx, &user, user.Name+"'s group")

		return user, err
	})
	if err != nil {
		return err
	}

	c.Successf("Created %s <%s> as the owner of %q.", console.Escape(user.Name), console.Escape(user.Email), user.Name+"'s group")

	return nil
}

// ask fills in the values the flags left out by prompting for them.
func (cmd *CreateUser) ask(ctx context.Context, c *console.Console) (newUser, error) {
	input := newUser{Name: strings.TrimSpace(cmd.name), Email: cmd.email, Password: cmd.password}

	var err error
	if input.Name == "" {
		if input.Name, err = c.Ask(ctx, "Name", console.Required()); err != nil {
			return input, err
		}
	}
	if input.Email == "" {
		if input.Email, err = c.Ask(ctx, "Email address", console.Required()); err != nil {
			return input, err
		}
	}
	if input.Password == "" {
		if input.Password, err = c.Secret(ctx, "Password (at least 12 characters)", console.Required()); err != nil {
			return input, err
		}
	}

	// Logins compare emails case-sensitively on SQLite and PostgreSQL, and
	// the login form lowercases what it receives, so store it lowercased.
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))

	return input, nil
}
