import { useEffect, useRef } from "react";

// Call from event handlers so work started on this page ends on navigation.
export function usePageSignal() {
  const controller = useRef<AbortController | null>(null);
  useEffect(() => {
    const current = new AbortController();
    controller.current = current;
    return () => current.abort();
  }, []);
  return () => controller.current?.signal;
}
