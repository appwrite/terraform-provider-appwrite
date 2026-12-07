package app

import (
	"github.com/appwrite/sdk-for-go/v7/apps"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

// NewSecretResource returns appwrite_app_secret, a client secret a
// confidential app authenticates with at the token endpoint.
func NewSecretResource() resource.Resource {
	return &credentialResource{kind: credentialKind{
		typeName: "_app_secret",
		noun:     "secret",
		description: "Manages a client secret of an Appwrite Cloud app, which a confidential app presents " +
			"as its client_secret to the project's OAuth2 token endpoint. Destroying it revokes it.",
		secretDesc: "The client secret. Appwrite shows it only when it is created, so it is empty for a " +
			"secret that was imported.",
		create: func(client *apps.Apps, appID string) (credential, error) {
			s, err := client.CreateSecret(appID)
			if err != nil {
				return credential{}, err
			}
			return credential{id: s.Id, appID: s.AppId, secret: s.Secret, hint: s.Hint, createdAt: s.CreatedAt}, nil
		},
		// The read route always sends an empty secret, whoever asks.
		get: func(client *apps.Apps, appID, id string) (credential, error) {
			s, err := client.GetSecret(appID, id)
			if err != nil {
				return credential{}, err
			}
			return credential{id: s.Id, appID: s.AppId, hint: s.Hint, createdAt: s.CreatedAt}, nil
		},
		delete: func(client *apps.Apps, appID, id string) error {
			_, err := client.DeleteSecret(appID, id)
			return err
		},
	}}
}
