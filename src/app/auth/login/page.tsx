import { redirect } from "next/navigation";
import { settings, signupEnabled } from "@/lib/console-auth";
import { LoginWait } from "./login-wait";

export const metadata = {
  title: "Connecting · Hyperlooms",
  robots: { index: false },
};

export default async function LoginPage({
  searchParams,
}: {
  searchParams: Promise<{ mode?: string }>;
}) {
  const signup = (await searchParams).mode === "signup";
  let config;
  try {
    config = settings();
  } catch {
    redirect("/console?auth=unavailable");
  }
  if (signup && !signupEnabled()) redirect("/console?auth=private");
  return <LoginWait signup={signup} compute={Boolean(config.api)} />;
}
