"""INI parsing preserves exact section names and rejects ambiguous inherited settings."""
def _managed_ini(base,components,filename,mutate):
    def transform(raw):
        parser=configparser.ConfigParser(interpolation=None,strict=True,default_section='default')
        parser.read_string(raw.decode('utf-8-sig'))
        if len({name.casefold() for name in parser.sections()})!=len(parser.sections()):raise ValueError('ambiguous sections')
        if parser.defaults() or any(name.casefold()=='default' for name in parser.sections()):raise ValueError('ambiguous defaults')
        mutate(parser)
        output=io.StringIO();parser.write(output);return output.getvalue().encode('utf-8')
    _managed_file(base,components,filename,transform)

def _managed_section(parser,name):
    # Canonicalize only managed sections; keep owner-defined section names untouched.
    existing=next((section for section in parser.sections() if section.casefold()==name.casefold()),None)
    if existing is not None and existing!=name:
        values=dict(parser[existing]);parser.remove_section(existing);parser.add_section(name)
        parser[name].update(values)
    elif existing is None:parser.add_section(name)
    return parser[name]
