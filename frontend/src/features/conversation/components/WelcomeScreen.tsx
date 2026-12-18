import { SERVICE_PROFILE } from '../meta';

export function WelcomeScreen({ onPrompt, disabled }: { onPrompt: (text: string) => void; disabled?: boolean }) {
  return (
    <div className="mx-auto flex min-h-full w-full max-w-[780px] flex-col justify-center px-4 py-10 sm:px-7">
      <div className="animate-fade-up">
        <h1 className="text-[30px] font-bold leading-[1.25] tracking-[-0.03em] text-ink sm:text-[36px]">
          你好，我是 {SERVICE_PROFILE.assistant_name}。
          <br />
          <span className="text-ink-300">请描述您的问题</span>
        </h1>
        <p className="mt-4 max-w-[620px] text-[13.5px] leading-relaxed text-ink-500">{SERVICE_PROFILE.welcome_message}</p>
      </div>

      <div className="mt-8 grid gap-2.5 sm:grid-cols-2">
        {SERVICE_PROFILE.quick_questions.map((question, idx) => (
          <button
            key={question}
            type="button"
            disabled={disabled}
            onClick={() => onPrompt(question)}
            style={{ animationDelay: `${80 + idx * 60}ms` }}
            className="animate-fade-up rounded-2xl border border-sand-200 bg-paper p-4 text-left transition-all duration-200 hover:-translate-y-0.5 hover:border-sand-300 hover:shadow-lift disabled:cursor-not-allowed disabled:opacity-60"
          >
            <span className="text-[13.5px] font-medium leading-relaxed text-ink">{question}</span>
          </button>
        ))}
      </div>
    </div>
  );
}
