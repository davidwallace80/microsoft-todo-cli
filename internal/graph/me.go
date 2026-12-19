package graph

import "context"

// User is the signed-in user's profile.
type User struct {
	ID                string `json:"id"`
	DisplayName       string `json:"displayName"`
	UserPrincipalName string `json:"userPrincipalName"`
	Mail              string `json:"mail"`
}

// Me returns the signed-in user's profile.
func (c *Client) Me(ctx context.Context) (*User, error) {
	var u User
	if err := c.do(ctx, "GET", "/me?$select=id,displayName,userPrincipalName,mail", nil, &u); err != nil {
		return nil, err
	}
	return &u, nil
}
