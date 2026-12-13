import {
	type ComponentProps,
	type FormEvent,
	type ReactNode,
	useCallback,
	useEffect,
	useId,
	useRef,
	useState,
} from "react";

/** Runs something that can fail, and keeps its progress and its error. */
export function useTask() {
	const [busy, setBusy] = useState(false);
	const [error, setError] = useState("");
	const run = useCallback(async (fn: () => Promise<unknown>) => {
		setBusy(true);
		setError("");
		try {
			await fn();
			return true;
		} catch (e) {
			setError(e instanceof Error ? e.message : String(e));
			return false;
		} finally {
			setBusy(false);
		}
	}, []);
	return { busy, error, run };
}

/** Loads a value once, and again when reload is called. */
export function useLoad<T>(load: () => Promise<T>) {
	const [data, setData] = useState<T>();
	const [error, setError] = useState("");
	const latest = useRef(load);
	latest.current = load;
	const reload = useCallback(
		() =>
			latest.current().then(
				(value) => {
					setData(value);
					setError("");
				},
				(e: Error) => setError(e.message),
			),
		[],
	);
	useEffect(() => {
		reload();
	}, [reload]);
	return { data, error, reload };
}

export const ErrorText = ({ children }: { children: ReactNode }) =>
	children ? (
		<p className="error" role="alert">
			{children}
		</p>
	) : null;

type FieldProps = ComponentProps<"input"> & { label: string; hint?: string };

export function Field({ label, hint, className, ...input }: FieldProps) {
	const id = useId();
	return (
		<div className={`field ${className ?? ""}`}>
			<label htmlFor={id}>{label}</label>
			<input
				id={id}
				aria-describedby={hint ? `${id}-hint` : undefined}
				{...input}
			/>
			{hint && <small id={`${id}-hint`}>{hint}</small>}
		</div>
	);
}

export const Check = ({
	label,
	...input
}: ComponentProps<"input"> & { label: string }) => (
	<label className="check">
		<input type="checkbox" {...input} />
		<span>{label}</span>
	</label>
);

export function Choice<T extends string>({
	label,
	value,
	options,
	onChange,
	disabled,
}: {
	label: string;
	value: T;
	options: [T, string][];
	onChange: (value: T) => void;
	disabled?: boolean;
}) {
	return (
		<fieldset className="choice" disabled={disabled}>
			<legend>{label}</legend>
			{options.map(([option, text]) => (
				<button
					key={option}
					type="button"
					aria-pressed={option === value}
					onClick={() => onChange(option)}
				>
					{text}
				</button>
			))}
		</fieldset>
	);
}

/** A form that reports its own progress and errors. */
export function Form({
	onSubmit,
	submit,
	children,
	disabled,
}: {
	onSubmit: (data: FormData) => Promise<unknown>;
	submit: string;
	children: ReactNode;
	disabled?: boolean;
}) {
	const { busy, error, run } = useTask();
	const handle = (event: FormEvent<HTMLFormElement>) => {
		event.preventDefault();
		const data = new FormData(event.currentTarget);
		run(() => onSubmit(data));
	};
	return (
		<form onSubmit={handle}>
			{children}
			<ErrorText>{error}</ErrorText>
			<button type="submit" className="primary" disabled={busy || disabled}>
				{submit}
			</button>
		</form>
	);
}

/** Asks again before it does something that cannot be undone. */
export function Confirm({
	label,
	confirm,
	onConfirm,
	danger = true,
}: {
	label: string;
	confirm: string;
	onConfirm: () => void;
	danger?: boolean;
}) {
	const [asking, setAsking] = useState(false);
	if (!asking)
		return (
			<button type="button" onClick={() => setAsking(true)}>
				{label}
			</button>
		);
	return (
		<span className="confirm">
			<button
				type="button"
				className={danger ? "danger" : "primary"}
				onClick={() => {
					setAsking(false);
					onConfirm();
				}}
			>
				{confirm}
			</button>
			<button type="button" onClick={() => setAsking(false)}>
				Cancel
			</button>
		</span>
	);
}

export function Copy({
	text,
	label = "Copy",
}: {
	text: string;
	label?: string;
}) {
	const [copied, setCopied] = useState(false);
	useEffect(() => {
		if (!copied) return;
		const timer = setTimeout(() => setCopied(false), 1500);
		return () => clearTimeout(timer);
	}, [copied]);
	return (
		<button
			type="button"
			onClick={() =>
				navigator.clipboard.writeText(text).then(() => setCopied(true))
			}
		>
			{copied ? "Copied" : label}
		</button>
	);
}

/** Shows a one-time link, which cannot be shown again. */
export const SecretLink = ({ url, note }: { url: string; note: string }) => (
	<div className="secret">
		<p>{note}</p>
		<code>{url}</code>
		<Copy text={url} label="Copy link" />
	</div>
);

export const formatDate = (ms: number) =>
	new Date(ms).toLocaleString(undefined, {
		dateStyle: "medium",
		timeStyle: "short",
	});
