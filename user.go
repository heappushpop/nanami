package main

import (
	"context"
	"errors"
	"fmt"
	"golang.org/x/crypto/bcrypt"
)

func newUserCommand(name string) error {
	fmt.Print("password: ")

	var password string

	if _, err := fmt.Scanln(&password); err != nil {
		return err
	}

	if len(name) < 1 || len(name) > 16 {
		return errors.New("user name should be between 1 and 16 characters")
	}

	if len(password) < 16 || len(password) > 72 {
		return errors.New("password should be between 16 and 72 characters")
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)

	if err != nil {
		return err
	}

	user := &user{
		name:         name,
		passwordHash: passwordHash,
	}

	if err := newUser(context.Background(), user); err != nil {
		return err
	}

	return nil
}
