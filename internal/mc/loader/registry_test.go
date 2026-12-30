package loader

import (
	"context"
	"errors"
	"testing"

	"github.com/NoelOrin/kusa/internal/config"
)

func TestRegistryHasSevenResolvers(t *testing.T) {
	registry := NewRegistry(newFakeFetcher(), config.Launcher{})
	kinds := []Kind{Fabric, LegacyFabric, Forge, NeoForge, OptiFine, LiteLoader, LabyMod}
	for _, kind := range kinds {
		resolver, err := registry.Resolver(kind)
		if err != nil {
			t.Fatalf("Resolver(%s) error: %v", kind, err)
		}
		if resolver == nil || resolver.Kind() != kind {
			t.Fatalf("Resolver(%s) = %v", kind, resolver)
		}
	}
	for _, kind := range []Kind{Quilt, Vanilla, "weird"} {
		if _, err := registry.Resolver(kind); !errors.Is(err, ErrUnsupported) {
			t.Fatalf("Resolver(%s) 应返回 ErrUnsupported, got %v", kind, err)
		}
	}
	if _, err := registry.Versions(context.Background(), Quilt, "1.20.4"); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("Quilt.Versions 应返回 ErrUnsupported, got %v", err)
	}
	if _, err := registry.Resolve(context.Background(), Spec{Kind: Quilt, GameVersion: "1.20.4"}, ResolveOptions{}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("Quilt.Resolve 应返回 ErrUnsupported, got %v", err)
	}
}

func TestRegistryResolveVanillaUnsupported(t *testing.T) {
	registry := NewRegistry(newFakeFetcher(), config.Launcher{})
	if _, err := registry.Resolve(context.Background(), Spec{Kind: Vanilla, GameVersion: "1.20.4"}, ResolveOptions{}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("Vanilla.Resolve 应返回 ErrUnsupported, got %v", err)
	}
}
