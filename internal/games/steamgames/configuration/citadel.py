"""Keep Citadel transport allocations authoritative and replace the unsafe factory admin password."""
def configure_citadel(recipe,base):
    primary=int(os.environ['TYRAVEX_GAME_HOST_PORT'])
    if not 1024<=primary<=65534:raise ValueError('invalid allocation')
    def game(parser):
        transport=_managed_section(parser,'UWorks');transport['connectionport']=str(primary);transport['queryport']=str(primary+1)
        admin=_managed_section(parser,'/Script/Citadel.SocialManager')
        # Never publish a server with the vendor's publicly known administrator password.
        if admin.get('password','').strip().strip('"').lower() in ['', 'citadel123','youradminpassword']:
            admin['password']=secrets.token_hex(24)
    def engine(parser):_managed_section(parser,'URL')['port']=str(primary)
    _managed_ini(base,['Citadel','Saved','Config','LinuxServer'],'Game.ini',game)
    _managed_ini(base,['Citadel','Saved','Config','LinuxServer'],'Engine.ini',engine)
