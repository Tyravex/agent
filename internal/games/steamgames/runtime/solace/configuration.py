"""Render the reviewed direct-IP profile; networking and authentication policy are panel owned."""
import json
import re


def transform(old, values, port):
    if not re.fullmatch(r'[1-9][0-9]{3,4}',str(port)) or not 1024<=int(port)<=32767:
        raise ValueError('SOLACE_CONFIGURATION_INVALID')
    if len(old)>32768:raise ValueError('SOLACE_CONFIGURATION_INVALID')
    if old:
        def unique(rows):
            result={}
            for key,value in rows:
                if key in result:raise ValueError('SOLACE_CONFIGURATION_INVALID')
                result[key]=value
            return result
        previous=json.loads(old.decode('utf-8'),object_pairs_hook=unique)
        if not isinstance(previous,dict) or len(previous)>64:raise ValueError('SOLACE_CONFIGURATION_INVALID')
    defaults={'SERVER_NAME':'Tyravex Solace Crafting','DESCRIPTION':'','MAX_PLAYERS':'4','WORLD_NAME':'Tyravex'}
    selected={key:values.get(key,default) for key,default in defaults.items()}
    for key,maximum in [('SERVER_NAME',64),('DESCRIPTION',256),('WORLD_NAME',32)]:
        value=selected[key]
        if not isinstance(value,str) or len(value.encode('utf-8'))>maximum or any(ord(c)<32 or ord(c)==127 for c in value):
            raise ValueError('SOLACE_CONFIGURATION_INVALID')
    if not selected['SERVER_NAME'].strip() or not re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9_-]{0,31}',selected['WORLD_NAME']):
        raise ValueError('SOLACE_CONFIGURATION_INVALID')
    if not re.fullmatch(r'(?:[1-9]|1[0-6])',selected['MAX_PLAYERS']):raise ValueError('SOLACE_CONFIGURATION_INVALID')
    result={'name':selected['SERVER_NAME'],'description':selected['DESCRIPTION'],'port':int(port),
            'steamQueryPort':int(port),'isPrivate':True,'password':'','requireSteamID':True,
            'maxPlayers':int(selected['MAX_PLAYERS']),'allowAdmin':False,'adminPassword':'',
            'allowModerator':False,'moderatorPassword':'','worldSaveToUse':selected['WORLD_NAME'],'autoRestart':0}
    return (json.dumps(result,ensure_ascii=False,sort_keys=True)+'\n').encode('utf-8')
