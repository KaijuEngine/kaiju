local id=kaiju.assets.get("Content/"..kaiju.params().file).id
kaiju.assets.set_texture_filter{id=id,mode="Nearest"}
