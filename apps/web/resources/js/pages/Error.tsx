interface Props {
    error: {
        status: number;
        message: string;
    };
}

export default function Error({ error }: Props) {
    return (
        <>
            <div className="flex min-h-screen items-center justify-center px-6">
                <main className="flex items-center gap-4 text-muted">
                    <span className="border-r border-border pr-4 text-lg font-medium text-foreground">
                        {error.status}
                    </span>
                    <p className="text-sm">{error.message}</p>
                </main>
            </div>
        </>
    );
}
