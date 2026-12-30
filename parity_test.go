package bedsim

import (
	"github.com/chewxy/math32"
	"math"
	"testing"

	"github.com/df-mc/dragonfly/server/block"
	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/go-gl/mathgl/mgl32"
	movementblock "github.com/oomph-ac/bedsim/block"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

type fixedEffects map[int32]int32

func (e fixedEffects) GetEffect(effectID int32) (int32, bool) {
	amplifier, ok := e[effectID]
	return amplifier, ok
}

func TestJumpBoostUsesZeroBasedEffectAmplifier(t *testing.T) {
	sim := &Simulator{Effects: fixedEffects{packet.EffectJumpBoost: 0}}
	state := newBaseState()

	sim.applyInput(state, InputState{})

	if want := float32(0.52); math32.Abs(state.JumpHeight-want) > 1e-6 {
		t.Fatalf("expected jump boost I height %v, got %v", want, state.JumpHeight)
	}
}

func TestLevitationUsesZeroBasedEffectAmplifier(t *testing.T) {
	sim := &Simulator{World: mockWorld{}, Effects: fixedEffects{packet.EffectLevitation: 0}}
	state := newBaseState()
	state.HasGravity = false

	sim.SimulateState(state)

	if want := float32(0.01); math32.Abs(state.Vel.Y()-want) > 1e-6 {
		t.Fatalf("expected levitation I velocity %v, got %v", want, state.Vel.Y())
	}
}

func TestSlowFallingOnlyChangesGravityWhileDescending(t *testing.T) {
	sim := &Simulator{World: mockWorld{}, Effects: fixedEffects{packet.EffectSlowFalling: 0}}
	state := newBaseState()
	state.Vel = mgl32.Vec3{0, 0.2}
	state.Gravity = NormalGravity
	state.SlowFalling = true

	sim.SimulateState(state)

	if want := float32((0.2 - NormalGravity) * NormalGravityMultiplier); math32.Abs(state.Vel.Y()-want) > 1e-6 {
		t.Fatalf("expected normal gravity while ascending, want %v, got %v", want, state.Vel.Y())
	}
}

func TestBedrockStepHeight(t *testing.T) {
	if want := float32(0.5625); StepHeight != want {
		t.Fatalf("expected Bedrock step height %v, got %v", want, StepHeight)
	}
}

func TestBedBounceUsesVanillaRestitutionWithoutCap(t *testing.T) {
	sim := &Simulator{BlockSemantics: overrideBlockSemantics{semantics: movementblock.MovementSemantics{Bounce: movementblock.BounceBed}}}
	state := newBaseState()

	if got, want := sim.restitution(state, -2, block.Air{}, true), float32(1.5); math32.Abs(got-want) > 1e-6 {
		t.Fatalf("expected bed bounce %v, got %v", want, got)
	}
	if got, want := sim.restitution(state, -1, block.Air{}, true), float32(0.75); math32.Abs(got-want) > 1e-6 {
		t.Fatalf("expected bed bounce %v, got %v", want, got)
	}
}

func TestTinyVelocityIsNotDiscardedPrematurely(t *testing.T) {
	sim := &Simulator{World: mockWorld{}}
	state := newBaseState()
	state.HasGravity = false
	state.Vel = mgl32.Vec3{2e-7, 0, 0}

	sim.SimulateState(state)

	if state.Vel.X() == 0 {
		t.Fatal("expected Bedrock-scale tiny velocity to remain non-zero")
	}
}

func TestSlowFallingChangesGlideGravity(t *testing.T) {
	sim := &Simulator{World: mockWorld{}, Inventory: mockInventory{hasElytra: true}}
	state := newBaseState()
	state.Gliding = true
	state.Gravity = NormalGravity
	state.SlowFalling = true
	state.Vel[1] = -0.01

	sim.SimulateState(state)

	if want := float32(-0.011025); math32.Abs(state.Vel.Y()-want) > 1e-6 {
		t.Fatalf("expected slow-falling glide velocity %v, got %v", want, state.Vel.Y())
	}
}

func TestSlowFallingChangesGlideGravityWhileAscending(t *testing.T) {
	state := newBaseState()
	state.Gravity = NormalGravity
	state.SlowFalling = true
	state.Vel[1] = 0.2

	(&Simulator{}).simulateGlide(state)

	if want := float32(0.19355); math32.Abs(state.Vel.Y()-want) > 1e-6 {
		t.Fatalf("expected ascending glide to use slow-falling gravity %v, got %v", want, state.Vel.Y())
	}
}

func TestGlideLimitsFallDistanceDuringShallowDescent(t *testing.T) {
	state := newBaseState()
	state.FallDistance = 5
	state.Vel[1] = -0.4

	(&Simulator{}).simulateGlide(state)

	if state.FallDistance != 1 {
		t.Fatalf("expected shallow glide descent to set fall distance to 1, got %v", state.FallDistance)
	}
}

func TestGlidePreservesFallDistanceDuringFastDescent(t *testing.T) {
	state := newBaseState()
	state.FallDistance = 5
	state.Vel[1] = -0.6

	(&Simulator{}).simulateGlide(state)

	if state.FallDistance != 5 {
		t.Fatalf("expected fast glide descent to preserve fall distance, got %v", state.FallDistance)
	}
}

func TestGlideFallDistance(t *testing.T) {
	for _, test := range []struct {
		name                            string
		fallDistance, velocityY, movedY float32
		want                            float32
	}{
		{name: "shallow descent", fallDistance: 12, velocityY: -0.25, movedY: -0.25, want: 1.25},
		{name: "threshold keeps the fall", fallDistance: 12, velocityY: -0.5, movedY: -0.25, want: 12.25},
		{name: "steep descent", fallDistance: 12, velocityY: -1, movedY: -1, want: 13},
		{name: "level", fallDistance: 12, velocityY: 0, movedY: 0, want: 1},
		{name: "climb", fallDistance: 12, velocityY: 0.25, movedY: 0.25, want: 0},
		{name: "dive turned into a climb", fallDistance: 12, velocityY: -1, movedY: 0.25, want: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := GlideFallDistance(test.fallDistance, test.velocityY, test.movedY); got != test.want {
				t.Fatalf("fall distance = %v, want %v", got, test.want)
			}
		})
	}
}

func TestSneakEdgeProtectionRequiresGround(t *testing.T) {
	sim := &Simulator{World: staticWorld{chunkLoaded: true, boxes: []cube.BBox32{
		cube.Box32(-1, -1, -1, 0, 0, 1),
	}}}
	state := newBaseState()
	state.Sneaking = true
	state.OnGround = false
	state.FallDistance = 0.1
	state.Vel = mgl32.Vec3{0.5, 0, 0}

	sim.avoidEdge(state)

	if state.Vel.X() != 0.5 {
		t.Fatalf("edge protection ran while airborne: %v", state.Vel)
	}
}

// TestTrigTableIndexTruncatesNegativeAngles pins vanilla's index for negative
// angles: round the scaled angle, add the quarter turn, truncate, then wrap.
func TestTrigTableIndexTruncatesNegativeAngles(t *testing.T) {
	for bits := math.Float32bits(-7); bits > math.Float32bits(-6.99); bits -= 7 {
		angle := math.Float32frombits(bits)
		scaled := float32(angle * 10430.378)
		if got, want := MCCos(angle), mcSinTable[uint16(int32(scaled+16384))]; got != want {
			t.Fatalf("MCCos(%v) = %v, want %v", angle, got, want)
		}
		if got, want := MCSin(angle), mcSinTable[uint16(int32(scaled))]; got != want {
			t.Fatalf("MCSin(%v) = %v, want %v", angle, got, want)
		}
	}
}
