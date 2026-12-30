import { InstallCard } from "#core/ui/install-card.tsx";
import { Screen } from "#core/ui/shell.tsx";
import { about } from "../about.ts";
// futrx:home-imports

export default function Home() {
  return (
    <Screen title={about.name}>
      <InstallCard name={about.name} logo={about.logo} onHome />
      <p className="intro">{about.description}</p>
      <div className="columns">
        {/* futrx:home-cards */}
      </div>
    </Screen>
  );
}
