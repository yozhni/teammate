package main

import (
	"fmt"
	"strings"
)

type User struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

func NewUser(id int, name, email string) *User {
	return &User{
		ID:    id,
		Name:  name,
		Email: email,
	}
}

func (u *User) Validate() error {
	if u.Name == "" {
		return fmt.Errorf("name is required")
	}
	if !strings.Contains(u.Email, "@") {
		return fmt.Errorf("invalid email")
	}
	return nil
}

func (u *User) String() string {
	return fmt.Sprintf("User{ID: %d, Name: %s}", u.ID, u.Name)
}

type Repository interface {
	Find(id int) (*User, error)
	Save(u *User) error
	Delete(id int) error
}

type SQLRepository struct {
	db string
}

func NewSQLRepository(db string) *SQLRepository {
	return &SQLRepository{db: db}
}

func (r *SQLRepository) Find(id int) (*User, error) {
	return &User{ID: id, Name: "test"}, nil
}

func (r *SQLRepository) Save(u *User) error {
	return nil
}

func (r *SQLRepository) Delete(id int) error {
	return nil
}

func main() {
	user := NewUser(1, "alice", "alice@example.com")
	if err := user.Validate(); err != nil {
		fmt.Printf("Validation failed: %v\n", err)
		return
	}
	fmt.Println(user)
}
