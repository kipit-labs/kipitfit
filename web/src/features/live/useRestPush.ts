import { useEffect } from "react";

import { api } from "@/lib/api";
import { currentPushSubscription } from "@/lib/push";

// Below this, the push would land after the app is back anyway.
const minLeftMs = 2000;

/**
 * While a rest runs and the app is in the background, where it can't ring, the server pushes "rest over" to this
 * browser at endsAt. Back in the app, or the rest skipped or changed, the push is called off.
 */
export function useRestPush(endsAt: number) {
  useEffect(() => {
    let scheduled = false;
    const sync = async () => {
      if (document.visibilityState === "hidden") {
        if (endsAt - Date.now() < minLeftMs) return;
        const sub = await currentPushSubscription();
        if (!sub) return; // notifications off on this device
        scheduled = true;
        api.scheduleRest(endsAt, sub.endpoint).catch(() => (scheduled = false));
      } else if (scheduled) {
        scheduled = false;
        api.cancelRest().catch(() => {});
      }
    };
    document.addEventListener("visibilitychange", sync);
    return () => {
      document.removeEventListener("visibilitychange", sync);
      // A rest that ran out needs no call: the push is on its way.
      if (scheduled && Date.now() < endsAt - 1000) api.cancelRest().catch(() => {});
    };
  }, [endsAt]);
}
