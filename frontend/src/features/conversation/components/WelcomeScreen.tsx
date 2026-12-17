const PROMPTS = [
  '我昨天申请了退款，钱什么时候能到账？',
  '我的快递三天没更新了，怎么办？',
  'App 打开一直闪退怎么办？',
];

export function WelcomeScreen({ onPrompt, disabled }: { onPrompt: (text: string) => void; disabled?: boolean }) {
  return (
    <div className="mx-auto flex min-h-full w-full max-w-[780px] flex-col justify-center px-4 py-10 sm:px-7">
      <div className="animate-fade-up">
        <h1 className="text-[30px] font-bold leading-[1.25] tracking-[-0.03em] text-ink sm:text-[36px]">
          你好，我是 Aster。
          <br />
          <span className="text-ink-300">有什么可以帮你？</span>
        </h1>
      </div>

      <div className="mt-8 grid gap-2.5 sm:grid-cols-3">
        {PROMPTS.map((question, idx) => (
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
