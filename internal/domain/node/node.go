package node

import (
	"time"
	"uuid"
)

type Node struct {
	ID        uuid.UUID
	Name      Name
	ParentID  *uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time
}
