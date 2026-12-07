package app

import (
	"github.com/appwrite/sdk-for-go/v7/apps"
	"github.com/appwrite/sdk-for-go/v7/models"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

// NewKeyResource returns appwrite_app_key, a key the app's own backend sends
// to Appwrite to act as the app.
func NewKeyResource() resource.Resource {
	return &credentialResource{kind: credentialKind{
		typeName: "_app_key",
		noun:     "key",
		description: "Manages a key of an Appwrite Cloud app. An app key carries no scopes: the app's " +
			"backend sends it in the X-Appwrite-Key header, with the app ID in X-Appwrite-App, to list " +
			"the app's installations and create installation access tokens. Destroying it revokes it.",
		secretDesc: "The key's secret. Appwrite returns it to a project key with the apps.write scope, so it " +
			"is filled in on import too; with apps.read alone, the value already in state is kept.",
		create: func(client *apps.Apps, appID string) (credential, error) {
			k, err := client.CreateKey(appID)
			if err != nil {
				return credential{}, err
			}
			return fromKey(k), nil
		},
		get: func(client *apps.Apps, appID, id string) (credential, error) {
			k, err := client.GetKey(appID, id)
			if err != nil {
				return credential{}, err
			}
			return fromKey(k), nil
		},
		delete: func(client *apps.Apps, appID, id string) error {
			_, err := client.DeleteKey(appID, id)
			return err
		},
	}}
}

func fromKey(k *models.AppKey) credential {
	return credential{id: k.Id, appID: k.AppId, secret: k.Secret, hint: k.Hint, createdAt: k.CreatedAt}
}
