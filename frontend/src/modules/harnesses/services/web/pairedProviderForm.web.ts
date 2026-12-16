import { ACCOUNT_LABEL_MAX_LENGTH } from "@/modules/harnesses/constants/web/accounts.web.ts";
import type {
  AgentAuthProvider,
  PairedHarnessFamily,
} from "@/core/models/auth.ts";
import { harnessAuthRegistryService } from "@/core/services/harnessAuthRegistryService.ts";

// The rules of the "Add provider" dialog in Settings → Harnesses: which
// vendors a CLI family can still add, which family the dialog opens on, and
// the label a new key starts with.
class PairedProviderFormLogic {
  /** The vendors of a family without a saved key, in catalog order. */
  addable(family: PairedHarnessFamily | undefined): AgentAuthProvider[] {
    return (family?.providers ?? []).filter(
      (entry) => !harnessAuthRegistryService.hasSavedLogin(entry),
    );
  }

  /** Whether every vendor of every family already has a saved key. */
  allAdded(families: PairedHarnessFamily[]): boolean {
    return families.every((family) => this.addable(family).length === 0);
  }

  /** The family the dialog opens on: the first with a vendor left to add,
   *  else the first. */
  initialFamily(families: PairedHarnessFamily[]): string {
    const open = families.find((family) => this.addable(family).length > 0);
    return (open ?? families[0])?.family ?? "";
  }

  /** The vendor's name, such as "MiniMax". */
  vendorName(entry: AgentAuthProvider): string {
    return entry.pairing?.vendor ?? entry.label;
  }

  /** The name of the key the vendor issues, such as "MiniMax API key". */
  credentialLabel(entry: AgentAuthProvider): string {
    return (
      entry.authentication.apiKey?.credentialLabel || `${entry.label} API key`
    );
  }

  /** The label a vendor's first key starts with: the vendor's name. */
  defaultLabel(entry: AgentAuthProvider): string {
    return this.vendorName(entry).slice(0, ACCOUNT_LABEL_MAX_LENGTH);
  }

  /** The account label once `next` is picked: its default label, unless the
   *  admin replaced the previous pick's default with a label of their own. */
  labelAfterPick(
    current: string,
    previous: AgentAuthProvider | undefined,
    next: AgentAuthProvider,
  ): string {
    const untouched =
      !current.trim() ||
      (previous !== undefined && current === this.defaultLabel(previous));
    return untouched ? this.defaultLabel(next) : current;
  }

  /** Whether the form holds everything a save needs. */
  canSubmit(label: string, apiKey: string): boolean {
    return label.trim() !== "" && apiKey.trim() !== "";
  }
}

export const pairedProviderForm = new PairedProviderFormLogic();
