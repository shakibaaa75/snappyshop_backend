"use client";

import { DevicesSessions } from "@/components/account/DevicesSessions";
import {
  SettingsCard,
  SettingsPageHeader,
} from "@/components/seller/settings/settings-ui";

export default function DevicesSessionsPage() {
  return (
    <>
      <SettingsPageHeader
        title="Devices & sessions"
        description="Devices that are signed in to your account. Signing a device out takes effect immediately."
      />
      <SettingsCard className="max-w-2xl">
        <DevicesSessions />
      </SettingsCard>
    </>
  );
}
