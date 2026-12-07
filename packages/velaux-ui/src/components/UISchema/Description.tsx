import React from 'react';
import i18n from 'i18next';

type Props = {
  html: string;
  // docs is the field's Learn more link, kept beside the text.
  docs?: React.ReactNode;
};

// Description is a field's help on one line, with more to read the rest. More
// shows only while the text overflows its line, as measured, so the same help
// may need it in a narrow column and not in a wide one. The docs link shows
// with the whole text, so it never sits beside more.
const Description = ({ html, docs }: Props) => {
  const [open, setOpen] = React.useState(false);
  const [overflows, setOverflows] = React.useState(false);
  const text = React.useRef<HTMLSpanElement>(null);
  React.useLayoutEffect(() => {
    const el = text.current;
    if (!el || open) {
      return;
    }
    const check = () => setOverflows(el.scrollWidth > el.clientWidth + 1);
    check();
    if (typeof ResizeObserver === 'undefined') {
      return;
    }
    const observer = new ResizeObserver(check);
    observer.observe(el);
    return () => observer.disconnect();
  }, [html, open]);
  if (!html && !docs) {
    return null;
  }
  return (
    <div className={`ui-schema-description${open ? '' : ' clamped'}`}>
      <span ref={text} className="ui-schema-description-text" dangerouslySetInnerHTML={{ __html: html }} />
      {(open || !overflows) && docs}
      {(overflows || open) && (
        <a
          className="ui-schema-more"
          onClick={(e) => {
            e.preventDefault();
            setOpen(!open);
          }}
        >
          {open ? i18n.t('less') : i18n.t('more')}
        </a>
      )}
    </div>
  );
};

export default Description;
