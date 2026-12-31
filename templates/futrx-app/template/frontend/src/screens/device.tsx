import { useEffect, useState } from "react";

import { useAction } from "#core/hooks/use-action.ts";
import { buzz, keepScreenOn, location, share, speak } from "#core/platform/actions.ts";
import { capabilities } from "#core/platform/capabilities.ts";
import { clearSaved, usedSpace } from "#core/platform/storage.ts";
import { useWaiting } from "#core/hooks/use-store.ts";
import { fileSize } from "#core/services/format.ts";
import { ask, toast } from "#core/state/messages.ts";
import { Button } from "#core/ui/button.tsx";
import { Card, List, Row } from "#core/ui/card.tsx";
import { icons } from "#core/ui/icons.ts";
import { Screen } from "#core/ui/shell.tsx";
import { ErrorNote } from "#core/ui/states.tsx";
import { about } from "../about.ts";

const groups = capabilities();

export default function Device() {
  const { error, run } = useAction();
  const waiting = useWaiting().length;
  const [space, setSpace] = useState(0);
  const [release, setRelease] = useState<(() => void) | null>(null);
  useEffect(() => {
    usedSpace().then(setSpace, () => {});
  }, []);
  useEffect(() => () => release?.(), [release]);

  async function tryShare() {
    if ((await share({ title: about.name, url: window.location.origin })) === "copied") {
      toast("There is no share menu here, so the link was copied.");
    }
  }

  async function findMe() {
    const { latitude, longitude, accuracy } = await location();
    toast(`${latitude.toFixed(4)}, ${longitude.toFixed(4)}, give or take ${Math.round(accuracy)} m`);
  }

  async function clear() {
    if (await ask({ title: "Remove saved copies?", text: "The app forgets what it saved on this device for use without a connection. Nothing on the server is deleted, and what waits to be sent stays.", action: "Remove", danger: true })) {
      await clearSaved();
      setSpace(await usedSpace());
      toast("Removed from this device.");
    }
  }

  return (
    <Screen title="This device" backTo="/settings">
      <ErrorNote>{error}</ErrorNote>
      <Card title="Try it">
        <div className="actions">
          <Button icon={icons.Share} onClick={() => run(tryShare)}>Share</Button>
          <Button icon={icons.MapPin} onClick={() => run(findMe)}>Location</Button>
          <Button icon={icons.Volume2} onClick={() => run(async () => speak(`Hello from ${about.name}`))}>Speak</Button>
          <Button icon={icons.Smartphone} onClick={() => run(async () => buzz([20, 60, 20]))}>Vibrate</Button>
          <Button
            icon={icons.Sun}
            look={release ? "main" : "soft"}
            onClick={() =>
              run(async () => {
                const stop = release ? null : await keepScreenOn();
                setRelease(() => stop);
              })
            }
          >
            {release ? "Screen stays on" : "Keep screen on"}
          </Button>
        </div>
      </Card>
      <div className="columns">
        {groups.map((group) => (
          <Card title={group.name} key={group.name}>
            <List label={group.name}>
              {group.items.map(({ name, works }) => (
                <Row key={name} title={name} end={<span className={works ? "tag good" : "tag"}>{works ? "Works" : "Not here"}</span>} />
              ))}
            </List>
          </Card>
        ))}
        <Card title="Saved on this device">
          <div className="form">
            <List label="Saved on this device">
              <Row title={fileSize(space)} text="The app and your latest data, for use without a connection" />
              <Row title={waiting ? `${waiting} not sent yet` : "Nothing waits to be sent"} text="Added without a connection. It goes to the server when the app is open and connected" />
            </List>
            <Button icon={icons.Trash2} look="danger" onClick={() => run(clear)}>Remove saved copies</Button>
          </div>
        </Card>
      </div>
    </Screen>
  );
}
