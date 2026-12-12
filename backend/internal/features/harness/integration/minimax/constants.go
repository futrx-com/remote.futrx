package minimax

import "time"

const maxAPIKeyValidationResponseBytes = 1 << 20

const maxModelCatalogResponseBytes = 1 << 20

const (
	MiniMaxLabel                        = "MiniMax"
	MiniMaxAutoModelLabel               = "MiniMax default"
	MiniMaxDefaultModelContextWindow    = 204_800
	MiniMaxLargeModelContextWindow      = 1_000_000
	MiniMaxAPIBaseURL                   = "https://api.minimax.io/v1"
	MiniMaxModelsURL                    = MiniMaxAPIBaseURL + "/models"
	MiniMaxAPIValidationTimeout         = 10 * time.Second
	MiniMaxAPIKeyEnvironment            = "MINIMAX_API_KEY"
	MiniMaxWireAPI                      = "responses"
	MiniMaxReasoningDisabled            = "none"
	MiniMaxReasoningDisabledLabel       = "Think-Off"
	MiniMaxReasoningDisabledDescription = "Disable Adaptive Thinking"
	MiniMaxReasoningAdaptive            = "high"
	MiniMaxReasoningAdaptiveLabel       = "Adaptive"
	MiniMaxReasoningAdaptiveDescription = "Enable Adaptive Thinking"
	MiniMaxCLIName                      = "MiniMax (Codex harness)"
	MiniMaxImageLabel                   = "minimax"
	MiniMaxPersistentDevice             = "minimax-home"
	MiniMaxHostDirectory                = "minimax"
	MiniMaxAuthInstructions             = "MiniMax is available only with a Token Plan subscription. Add a Token Plan subscription key to use it in project chats; pay-as-you-go API keys are not supported."
	MiniMaxAPIKeyCreateURL              = "https://platform.minimax.io/subscribe/token-plan"
	MiniMaxAPIKeyCreateLabel            = "Get a MiniMax Token Plan subscription key"
	MiniMaxAPIKeyCredentialLabel        = "MiniMax Token Plan subscription key"
	MiniMaxTokenPlanKeyPrefix           = "sk-cp-"
	MiniMaxTokenPlanValidationURL       = MiniMaxAPIBaseURL + "/token_plan/remains"

	MiniMaxContainerHome        = "/root/.minimax"
	MiniMaxContainerCatalog     = MiniMaxContainerHome + "/model-catalog.json"
	MiniMaxContainerCatalogHash = MiniMaxContainerHome + "/.model-catalog.sha256"
)

// miniMaxModelPrefix starts every MiniMax-M model ID, lowercased, and
// miniMaxFirstImageGeneration is the first generation that takes images:
// MiniMax-M3.
const (
	miniMaxModelPrefix          = "minimax-m"
	miniMaxFirstImageGeneration = 3
)

// MiniMaxHarnessLabel names the harness: Codex with MiniMax's models. The
// pairing groups it with the other harnesses that run Codex against another
// vendor's models, under pairingFamily, labelled pairingFamilyLabel.
const (
	MiniMaxHarnessLabel = "MiniMax (Codex)"
	pairingFamily       = "withcodex"
	pairingFamilyLabel  = "Codex"
)

// MiniMax's sign-in and home, as the manifest declares them.
const (
	signInMethod = "token-plan"
	signInLabel  = "MiniMax Token Plan"
	// openAIKeyVariable would point the Codex CLI at OpenAI instead.
	openAIKeyVariable = "OPENAI_API_KEY"
	// homeDir is the CLI home in the user's home, homeVariable the variable
	// that moves it, and skillsDir the skills folder in it.
	homeDir      = ".minimax"
	homeVariable = "CODEX_HOME"
	skillsDir    = "skills"
)
