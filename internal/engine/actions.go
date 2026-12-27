package engine

type ActionName string

const (
	ActionPlaceInitialDisc     ActionName = "PlaceInitialDisc"
	ActionPlaceDisc            ActionName = "PlaceDisc"
	ActionStartChallenge       ActionName = "StartChallenge"
	ActionBid                  ActionName = "Bid"
	ActionPass                 ActionName = "Pass"
	ActionRevealNextOwnDisc    ActionName = "RevealNextOwnDisc"
	ActionRevealOpponentDisc   ActionName = "RevealOpponentDisc"
	ActionPickDiscToDiscard    ActionName = "PickDiscToDiscard"
	ActionChooseDiscToDiscard  ActionName = "ChooseDiscToDiscard"
	ActionTakeLastChance       ActionName = "TakeLastChance"
	ActionRefuseLastChance     ActionName = "RefuseLastChance"
	ActionDesignateFirstPlayer ActionName = "DesignateFirstPlayer"
	ActionForfeit              ActionName = "Forfeit"
)

type Action interface {
	Name() ActionName
}

type PlaceInitialDisc struct {
	Disc Disc
}

func (PlaceInitialDisc) Name() ActionName { return ActionPlaceInitialDisc }

type PlaceDisc struct {
	Disc Disc
}

func (PlaceDisc) Name() ActionName { return ActionPlaceDisc }

type StartChallenge struct {
	N int
}

func (StartChallenge) Name() ActionName { return ActionStartChallenge }

type Bid struct {
	K int
}

func (Bid) Name() ActionName { return ActionBid }

type Pass struct{}

func (Pass) Name() ActionName { return ActionPass }

type RevealNextOwnDisc struct{}

func (RevealNextOwnDisc) Name() ActionName { return ActionRevealNextOwnDisc }

type RevealOpponentDisc struct {
	Target PlayerID
}

func (RevealOpponentDisc) Name() ActionName { return ActionRevealOpponentDisc }

type PickDiscToDiscard struct {
	Index int
}

func (PickDiscToDiscard) Name() ActionName { return ActionPickDiscToDiscard }

type ChooseDiscToDiscard struct {
	Disc Disc
}

func (ChooseDiscToDiscard) Name() ActionName { return ActionChooseDiscToDiscard }

type TakeLastChance struct{}

func (TakeLastChance) Name() ActionName { return ActionTakeLastChance }

type RefuseLastChance struct{}

func (RefuseLastChance) Name() ActionName { return ActionRefuseLastChance }

type DesignateFirstPlayer struct {
	Player PlayerID
}

func (DesignateFirstPlayer) Name() ActionName { return ActionDesignateFirstPlayer }

type Forfeit struct{}

func (Forfeit) Name() ActionName { return ActionForfeit }
