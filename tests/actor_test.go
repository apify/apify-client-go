package apify_test

import (
	"encoding/json"
	"testing"

	apify "github.com/apify/apify-client-go"
)

// minimalActor returns a minimal Actor definition with the given name, suitable for create.
// The API requires at least one version, so a trivial source-files version "0.0" is embedded.
func minimalActor(name string) map[string]any {
	return map[string]any{
		"name":        name,
		"isPublic":    false,
		"description": "Integration test actor",
		"versions": []any{
			map[string]any{
				"versionNumber": "0.0",
				"sourceType":    "SOURCE_FILES",
				"buildTag":      "latest",
				"sourceFiles": []any{
					map[string]any{
						"name":    "Dockerfile",
						"format":  "TEXT",
						"content": "FROM apify/actor-node:20\nCOPY . ./\nCMD node main.js",
					},
					map[string]any{
						"name":    "main.js",
						"format":  "TEXT",
						"content": "console.log('hello from go client test');",
					},
				},
			},
		},
	}
}

func TestListActors(t *testing.T) {
	client := requireClient(t)
	ctx, cancel := testContext(t)
	defer cancel()

	page, err := client.Actors().List(ctx, apify.ActorListOptions{My: ptr(true), Limit: ptr(int64(5))})
	if err != nil {
		t.Fatalf("Actors().List: %v", err)
	}
	if page.Total < 0 {
		t.Fatalf("unexpected total: %d", page.Total)
	}
}

// listingState renders the Store listing fields of an Actor, with the values behind the pointers.
func listingState(actor apify.Actor) string {
	state, _ := json.Marshal(map[string]any{
		"isListed":   actor.IsListed,
		"listedAt":   actor.ListedAt,
		"delistedAt": actor.DelistedAt,
	})
	return string(state)
}

func TestGetActor(t *testing.T) {
	client := requireClient(t)
	ctx, cancel := testContext(t)
	defer cancel()

	created, err := client.Actors().Create(ctx, minimalActor(uniqueName("get")))
	if err != nil {
		t.Fatalf("create actor: %v", err)
	}
	defer func() { _ = client.Actor(created.ID).Delete(ctx) }()

	got, ok, err := client.Actor(created.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get actor: %v", err)
	}
	if !ok || got.ID != created.ID {
		t.Fatalf("expected to fetch created actor, got ok=%v %+v", ok, got)
	}
	// A new private Actor was never listed in Apify Store.
	if got.IsListed != nil || got.ListedAt != nil || got.DelistedAt != nil {
		t.Errorf("a new Actor has no listing state, got %s", listingState(got))
	}
}

// A public Store Actor reports its listing state.
func TestGetListedStoreActor(t *testing.T) {
	client := requireClient(t)
	ctx, cancel := testContext(t)
	defer cancel()

	got, ok, err := client.Actor("apify/hello-world").Get(ctx)
	if err != nil || !ok {
		t.Fatalf("get hello-world: ok=%v err=%v", ok, err)
	}
	if got.IsListed == nil || !*got.IsListed || got.ListedAt == nil {
		t.Errorf("a Store Actor is listed, got %s", listingState(got))
	}
}

func TestActorCRUDFlow(t *testing.T) {
	client := requireClient(t)
	ctx, cancel := testContext(t)
	defer cancel()

	created, err := client.Actors().Create(ctx, minimalActor(uniqueName("crud")))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	defer func() { _ = client.Actor(created.ID).Delete(ctx) }()

	actor := client.Actor(created.ID)

	if _, ok, err := actor.Get(ctx); err != nil || !ok {
		t.Fatalf("get: ok=%v err=%v", ok, err)
	}

	updated, err := actor.Update(ctx, map[string]any{"title": "Updated Title"})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Title != "Updated Title" {
		t.Fatalf("title not updated: %+v", updated)
	}

	if _, err := actor.Builds().List(ctx, apify.ListOptions{}); err != nil {
		t.Fatalf("builds list: %v", err)
	}
	if _, err := actor.Versions().List(ctx); err != nil {
		t.Fatalf("versions list: %v", err)
	}
}

func TestActorVersionCRUDFlow(t *testing.T) {
	client := requireClient(t)
	ctx, cancel := testContext(t)
	defer cancel()

	created, err := client.Actors().Create(ctx, minimalActor(uniqueName("ver")))
	if err != nil {
		t.Fatalf("create actor: %v", err)
	}
	defer func() { _ = client.Actor(created.ID).Delete(ctx) }()
	actor := client.Actor(created.ID)

	versionDef := map[string]any{
		"versionNumber": "0.1",
		"sourceType":    "SOURCE_FILES",
		"buildTag":      "latest",
		"sourceFiles":   []any{},
	}
	version, err := actor.Versions().Create(ctx, versionDef)
	if err != nil {
		t.Fatalf("create version: %v", err)
	}
	if version.VersionNumber != "0.1" {
		t.Fatalf("unexpected version: %+v", version)
	}

	if _, ok, err := actor.Version("0.1").Get(ctx); err != nil || !ok {
		t.Fatalf("get version: ok=%v err=%v", ok, err)
	}
	if _, err := actor.Versions().List(ctx); err != nil {
		t.Fatalf("list versions: %v", err)
	}
	if _, err := actor.Version("0.1").Update(ctx, map[string]any{"buildTag": "beta", "sourceType": "SOURCE_FILES", "sourceFiles": []any{}}); err != nil {
		t.Fatalf("update version: %v", err)
	}
	if err := actor.Version("0.1").Delete(ctx); err != nil {
		t.Fatalf("delete version: %v", err)
	}
}

func TestActorEnvVarCRUDFlow(t *testing.T) {
	client := requireClient(t)
	ctx, cancel := testContext(t)
	defer cancel()

	created, err := client.Actors().Create(ctx, minimalActor(uniqueName("env")))
	if err != nil {
		t.Fatalf("create actor: %v", err)
	}
	defer func() { _ = client.Actor(created.ID).Delete(ctx) }()
	actor := client.Actor(created.ID)

	// The actor was created with version "0.0"; attach env vars to it.
	envVars := actor.Version("0.0").EnvVars()

	if _, err := envVars.Create(ctx, apify.ActorEnvVar{Name: "MY_VAR", Value: "value1"}); err != nil {
		t.Fatalf("create env var: %v", err)
	}
	if _, ok, err := actor.Version("0.0").EnvVar("MY_VAR").Get(ctx); err != nil || !ok {
		t.Fatalf("get env var: ok=%v err=%v", ok, err)
	}
	if _, err := envVars.List(ctx); err != nil {
		t.Fatalf("list env vars: %v", err)
	}
	if _, err := actor.Version("0.0").EnvVar("MY_VAR").Update(ctx, apify.ActorEnvVar{Name: "MY_VAR", Value: "value2"}); err != nil {
		t.Fatalf("update env var: %v", err)
	}
	if err := actor.Version("0.0").EnvVar("MY_VAR").Delete(ctx); err != nil {
		t.Fatalf("delete env var: %v", err)
	}
}

// TestActorVersionActorPath checks that a multi-file version keeps the Actor's directory inside
// the upload, and that an update which sends the source without it removes it again.
func TestActorVersionActorPath(t *testing.T) {
	client := requireClient(t)
	ctx, cancel := testContext(t)
	defer cancel()

	created, err := client.Actors().Create(ctx, minimalActor(uniqueName("path")))
	if err != nil {
		t.Fatalf("create actor: %v", err)
	}
	defer func() { _ = client.Actor(created.ID).Delete(ctx) }()
	actor := client.Actor(created.ID)

	version, err := actor.Versions().Create(ctx, map[string]any{
		"versionNumber": "0.1",
		"sourceType":    "SOURCE_FILES",
		"buildTag":      "latest",
		"sourceFiles":   []any{},
		"actorPath":     "actors/typescript-actor",
	})
	if err != nil {
		t.Fatalf("create version: %v", err)
	}
	if version.ActorPath == nil || *version.ActorPath != "actors/typescript-actor" {
		t.Fatalf("created version: ActorPath = %v", version.ActorPath)
	}

	// An update of other fields keeps the path.
	updated, err := actor.Version("0.1").Update(ctx, map[string]any{"buildTag": "beta"})
	if err != nil {
		t.Fatalf("update build tag: %v", err)
	}
	if updated.ActorPath == nil || *updated.ActorPath != "actors/typescript-actor" {
		t.Fatalf("an update of the build tag must keep the path, got %v", updated.ActorPath)
	}

	// An update that sends the source without the path removes it.
	updated, err = actor.Version("0.1").Update(ctx, map[string]any{"sourceType": "SOURCE_FILES", "sourceFiles": []any{}})
	if err != nil {
		t.Fatalf("update source: %v", err)
	}
	if updated.ActorPath != nil {
		t.Fatalf("an update of the source without actorPath must remove it, got %q", *updated.ActorPath)
	}
}
