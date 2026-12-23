import { useState } from "react";
import { BTN_SECONDARY } from "@/core/ui/mobile/buttonClasses.ts";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";

export function SMTPTestPanel({
  defaultRecipient,
  testing,
  testMessage,
  onSendTest,
}: {
  defaultRecipient: string;
  testing: boolean;
  testMessage: string | null;
  onSendTest: (to: string) => void;
}) {
  const [testRecipient, setTestRecipient] = useState(defaultRecipient);

  return (
    <Div className="space-y-2 border-t border-line px-3 pb-3 pt-3">
      <Div className="space-y-1.5">
        <Span className="text-xs text-ink-300">Send a test email to</Span>
        <Input
          value={testRecipient}
          onChangeText={setTestRecipient}
          autoCapitalize="none"
          autoCorrect={false}
          keyboardType="email-address"
          className="h-10 w-full rounded-md border border-line bg-inset px-3 text-sm text-ink-100"
        />
      </Div>
      <Button
        disabled={testing}
        onClick={() => onSendTest(testRecipient)}
        className={`${BTN_SECONDARY} self-start`}
      >
        {testing && <Ico name="Loader" className="h-3.5 w-3.5" />}
        <Span>Send test email</Span>
      </Button>
      {!!testMessage && (
        <Span className="text-xs text-ink-300">{testMessage}</Span>
      )}
    </Div>
  );
}
