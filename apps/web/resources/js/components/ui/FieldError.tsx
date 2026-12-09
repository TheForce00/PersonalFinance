interface Props {
    id?: string;
    message?: string;
}

/** A form field's validation error, shown under the field. */
export default function FieldError({ id, message }: Props) {
    if (!message) {
        return null;
    }

    return (
        <p id={id} className="mt-1 text-sm text-danger">
            {message}
        </p>
    );
}
