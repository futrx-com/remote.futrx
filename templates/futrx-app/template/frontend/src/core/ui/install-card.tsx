import { useInstallOffer } from "#core/hooks/use-store.ts";
import { useSetting } from "#core/hooks/use-setting.ts";
import { install } from "#core/platform/install.ts";
import { Button, IconButton } from "#core/ui/button.tsx";
import { icons } from "#core/ui/icons.ts";

const TEXT = {
  installed: null,
  framed: <>Open it in its own window first, then install it from there.</>,
  button: <>It gets its own icon and window, and opens without a connection.</>,
  iphone: (
    <>
      In Safari, tap <icons.Share size={16} aria-hidden /> Share, then <icons.SquarePlus size={16} aria-hidden /> Add to Home Screen.
    </>
  ),
  menu: <>Open your browser&apos;s menu and choose Install or Add to Home screen.</>
};

// Offers to install the app. On Home it can be hidden for good; in Settings it always shows until the app is installed.
export function InstallCard({ name, logo, onHome = false }: { name: string; logo: string; onHome?: boolean }) {
  const offer = useInstallOffer();
  const [hidden, setHidden] = useSetting("installHidden", onHome); // Hidden until the choice has loaded, so it never flashes.
  if (offer === "installed" || (onHome && (hidden || offer === "menu"))) {
    return null;
  }
  return (
    <section className="card install">
      <img src={logo} alt="" width="52" height="52" />
      <div className="row-text">
        <strong>Install {name}</strong>
        <span>{TEXT[offer]}</span>
      </div>
      {onHome ? <IconButton icon={icons.X} label="Hide" onClick={() => setHidden(true)} /> : null}
      {offer === "button" ? (
        <Button look="main" icon={icons.Download} onClick={install}>
          Install
        </Button>
      ) : null}
      {offer === "framed" ? (
        <a className="button main" href={window.location.href} target="_blank" rel="noreferrer">
          <icons.ExternalLink size={18} aria-hidden />
          <span>Open in browser</span>
        </a>
      ) : null}
    </section>
  );
}
