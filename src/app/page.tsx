import { NetworkExperience } from "@/components/network-experience";
import { SiteHeader } from "@/components/site-header";
import { LoomMark } from "@/components/loom-artwork";
import { hasSession, signupEnabled } from "@/lib/console-auth";
import { hardware } from "@/lib/foundation-capabilities";

const repository = "https://github.com/appalla-karthik/Hyperlooms";
const questions = [
  {
    question: "Can I use or contribute a GPU today?",
    answer:
      "You can create a workspace and link a PC on a trusted private network. GPU jobs are limited to a controlled Windows test. A public marketplace and verified two-PC GPU results are still ahead.",
  },
  {
    question: "Do I need a GPU to sign up?",
    answer:
      "Any laptop with a browser can manage jobs. Only the provider PC needs compatible hardware to execute a workload.",
  },
  {
    question: "What can run on my PC?",
    answer:
      "The Windows preview accepts a built-in linear regression recipe. It runs natively as your Windows user, so only pair with a workspace you trust. You can stop the agent at any time.",
  },
  {
    question: "Who can see my results?",
    answer:
      "Your signed-in workspace controls access to job results. The selected provider processes the input, so keep sensitive data out of private tests.",
  },
  {
    question: "Is Hyperlooms fully decentralized?",
    answer:
      "GPU owners supply the hardware. A central service currently coordinates machine identities, job scheduling and results.",
  },
];

export default async function Home() {
  const signedIn = Boolean(await hasSession());
  const canRegister = signupEnabled();
  return (
    <>
      <a className="skip-link" href="#main">
        Skip to content
      </a>
      <SiteHeader signedIn={signedIn} canRegister={canRegister} />
      <a
        className="development-label floating-development-label"
        href="#progress"
      >
        <span className="status-dot" /> BUILDING IN THE OPEN
        <span className="label-divider" /> PRIVATE PREVIEW
      </a>
      <main id="main">
        <section
          className="hero-vista"
          id="hero-vista"
          aria-labelledby="hero-title"
        >
          <div className="hero-vista-copy section-shell">
            <h1 id="hero-title">
              Big ideas.
              <br />
              <em>Shared power.</em>
            </h1>
            <p className="hero-description">
              Your ambition shouldn’t be limited by your hardware. We’re
              building a community-powered GPU network for people ready to
              create.
            </p>
            <div className="hero-actions">
              <a className="button button-primary" href="#network">
                Explore the vision <span aria-hidden="true">↗</span>
              </a>
              <a
                className="hero-secondary"
                href={repository}
                target="_blank"
                rel="noopener noreferrer"
              >
                Follow the build <span aria-hidden="true">↗</span>
                <span className="sr-only"> on GitHub (opens in a new tab)</span>
              </a>
            </div>
            <p className="hero-note">
              A shared future for compute. Starting with AI.
            </p>
          </div>
          <a
            className="hero-scroll"
            href="#network"
            aria-label="Meet the network"
          >
            <span aria-hidden="true">↓</span> MEET THE NETWORK
          </a>
        </section>
        <div
          className="principles-strip section-shell"
          aria-label="Our principles"
        >
          <p>
            <span className="principle-icon" aria-hidden="true">
              ◎
            </span>{" "}
            Community-powered <span>By people, for people.</span>
          </p>
          <p>
            <span className="principle-icon" aria-hidden="true">
              ⌘
            </span>{" "}
            AI-first <span>A focused starting point.</span>
          </p>
          <p>
            <span className="principle-icon" aria-hidden="true">
              ↗
            </span>{" "}
            Built in the open <span>Progress you can follow.</span>
          </p>
        </div>
        <section
          className="network-section section-shell"
          id="network"
          aria-labelledby="network-title"
        >
          <div className="section-intro">
            <p className="eyebrow">ONE NETWORK. TWO SIDES.</p>
            <div className="section-heading-row">
              <h2 id="network-title">
                Great work takes
                <br />
                <em>a little connection.</em>
              </h2>
              <p>
                A GPU sitting idle somewhere could be the beginning of something
                extraordinary somewhere else.
              </p>
            </div>
          </div>
          <NetworkExperience />
        </section>
        <section
          className="belief-section section-shell"
          id="approach"
          aria-labelledby="approach-title"
        >
          <div className="belief-heading">
            <p className="eyebrow">HOW IT WORKS</p>
            <h2 id="approach-title">
              From a paired PC
              <br />
              <em>to a training result.</em>
            </h2>
          </div>
          <div className="belief-grid">
            <article>
              <span className="belief-number">01 / PAIR</span>
              <h3>Link a machine.</h3>
              <p>
                Create a short-lived code in your workspace. The provider enters
                it in the Windows app. Once the secure connection is live, the
                PC appears in Machines.
              </p>
            </article>
            <article>
              <span className="belief-number">02 / AUTHORIZE</span>
              <h3>Allow one job.</h3>
              <p>
                The provider checks the GPU and opts in for up to 15 minutes. An
                operator reviews the hardware before you can send the approved
                sample.
              </p>
            </article>
            <article>
              <span className="belief-number">03 / INSPECT</span>
              <h3>See the result.</h3>
              <p>
                Follow the job in your browser. When training finishes, review
                the weights, bias and prediction error, or download the full
                JSON result.
              </p>
            </article>
          </div>
        </section>
        <section
          className="progress-section"
          id="progress"
          aria-labelledby="progress-title"
        >
          <div className="section-shell progress-inner">
            <div className="progress-copy">
              <p className="eyebrow">HARDWARE SUPPORT</p>
              <h2 id="progress-title">
                What can I run
                <br />
                <em>on my machine?</em>
              </h2>
              <p>
                You can use the workspace without a GPU. To contribute compute,
                start with the provider’s local compatibility check.
              </p>
              <a
                className="text-link"
                href={
                  repository +
                  "/blob/main/docs/development/windows-directml-remote-test.md"
                }
              >
                Windows setup guide <span aria-hidden="true">↗</span>
              </a>
              <div className="progress-note">
                <span className="status-dot" />
                Private testing only. Public GPU access is still closed.
              </div>
            </div>
            <div className="build-ledger">
              <div className="ledger-heading">
                <span className="micro-label">PROVIDER HARDWARE</span>
                <span className="stage-tag">Private preview</span>
              </div>
              <ul>
                {hardware.map(({ name, status }) => (
                  <li key={name}>
                    <strong>{name}</strong>
                    <span>{status}</span>
                  </li>
                ))}
              </ul>
              <div className="next-milestone">
                <span className="micro-label">PROVIDER CONTROL</span>
                <p>
                  Linking a PC leaves GPU sharing off. The Windows test runs
                  without a sandbox. Use a trusted private network and
                  non-sensitive sample data.
                </p>
              </div>
            </div>
          </div>
        </section>
        <section
          className="faq-section section-shell"
          aria-labelledby="faq-title"
        >
          <div>
            <p className="eyebrow">A FEW THINGS TO KNOW</p>
            <h2 id="faq-title">
              Good questions.
              <br />
              <em>Straight answers.</em>
            </h2>
          </div>
          <div className="faq-list">
            {questions.map(({ question, answer }) => (
              <details key={question}>
                <summary>
                  {question}
                  <span className="faq-toggle" aria-hidden="true" />
                </summary>
                <p>{answer}</p>
              </details>
            ))}
          </div>
        </section>
        <section
          className="closing-section section-shell"
          aria-labelledby="closing-title"
        >
          <LoomMark className="closing-mark" />
          <p className="eyebrow">YOUR WORKSPACE</p>
          <h2 id="closing-title">
            Start with
            <br />
            <em>one machine.</em>
          </h2>
          <a
            className="button button-primary"
            href={
              signedIn
                ? "/console"
                : canRegister
                  ? "/auth/login?mode=signup"
                  : "/auth/login"
            }
          >
            {signedIn
              ? "Open workspace"
              : canRegister
                ? "Create your account"
                : "Sign in to console"}{" "}
            <span aria-hidden="true">↗</span>
          </a>
          <p className="closing-note">
            Explore the console and connect a trusted PC when you’re ready.
          </p>
        </section>
      </main>
      <footer className="site-footer section-shell">
        <a className="brand" href="#main" aria-label="Hyperlooms, back to top">
          hyperlooms
        </a>
        <p>Compute is better, together.</p>
        <div>
          <a href="/console">Console</a>
          <a href={repository + "/blob/main/agents/provider/README.md"}>
            Provider guide
          </a>
          <a
            href={`${repository}/blob/main/SECURITY.md`}
            target="_blank"
            rel="noopener noreferrer"
          >
            Security<span className="sr-only"> (opens in a new tab)</span>
          </a>
          <a href={repository} target="_blank" rel="noopener noreferrer">
            GitHub<span className="sr-only"> (opens in a new tab)</span>
          </a>
          <span>© {new Date().getFullYear()} Hyperlooms</span>
        </div>
      </footer>
    </>
  );
}
