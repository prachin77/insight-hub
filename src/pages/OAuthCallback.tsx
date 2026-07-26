import { useEffect } from "react";
import { useNavigate } from "react-router-dom";
import { toast } from "sonner";
import { API_BASE_URL } from "@/lib/api";
import { useAuth } from "@/contexts/AuthContext";

const OAuthCallback = () => {
  const navigate = useNavigate();
  const { login } = useAuth();

  useEffect(() => {
    let cancelled = false;

    const run = async () => {
      try {
        const res = await fetch(`${API_BASE_URL}/auth/me`, {
          method: "GET",
          credentials: "include",
        });
        const data = await res.json().catch(() => ({}));

        if (!res.ok || !data?.success) {
          throw new Error(data?.message || "OAuth login failed");
        }

        const u = data.data;
        if (!u?.id) {
          throw new Error("Invalid session user");
        }

        if (!cancelled) {
          login(
            {
              id: u.id,
              email: u.email || "",
              username: u.username || "",
              fullName: u.fullName,
            },
            true
          );
          toast.success("Signed in successfully.");
          navigate("/");
        }
      } catch (e: any) {
        if (!cancelled) {
          toast.error(e?.message || "OAuth login failed");
          navigate("/signin");
        }
      }
    };

    run();
    return () => {
      cancelled = true;
    };
  }, [login, navigate]);

  return (
    <div className="flex min-h-screen items-center justify-center bg-background px-4">
      <div className="w-full max-w-md rounded-2xl border border-border bg-card p-6 text-center shadow-sm">
        <p className="text-sm font-medium text-foreground">Signing you in…</p>
        <p className="mt-2 text-xs text-muted-foreground">Completing OAuth session.</p>
      </div>
    </div>
  );
};

export default OAuthCallback;

